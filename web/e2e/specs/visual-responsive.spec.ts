import fs from 'node:fs';
import path from 'node:path';
import type { Locator, Page, Request, Response } from '@playwright/test';
import type { NodeDTO } from '../../src/api/types';
import { buildHaproxyNodePayload, uniqueSuffix } from '../fixtures/test-data';
import {
  apiSeed,
  assertNoSymlinksOnPath,
  drainAndCloseContext,
  expect,
  SCREENSHOT_DIR,
  test,
  trackContextApiRequests,
} from '../fixtures/waygated-harness';

interface ViewportSpec {
  name: 'desktop' | 'tablet' | 'mobile';
  width: number;
  height: number;
}

interface RouteSpec {
  key: string;
  path: string;
  authenticated: boolean;
  readySelector: string;
  readyText?: string;
}

interface SeededIds {
  xrayNodeId: number;
  xrayNodeName: string;
  haproxyNodeId: number;
  haproxyNodeName: string;
  mixedChainId: number;
  userId: number;
  username: string;
}

const VIEWPORTS: ReadonlyArray<ViewportSpec> = [
  { name: 'desktop', width: 1440, height: 900 },
  { name: 'tablet', width: 1024, height: 768 },
  { name: 'mobile', width: 390, height: 844 },
];

function prepareScreenshotDir(): string {
  fs.mkdirSync(SCREENSHOT_DIR, { recursive: true, mode: 0o700 });
  fs.chmodSync(SCREENSHOT_DIR, 0o700);
  assertNoSymlinksOnPath(SCREENSHOT_DIR);
  return SCREENSHOT_DIR;
}

function buildRouteMatrix(seeded: SeededIds): RouteSpec[] {
  return [
    {
      key: 'login',
      path: '/login',
      authenticated: false,
      readySelector: 'h1#signin-title',
      readyText: 'waygate',
    },
    {
      key: 'overview',
      path: '/',
      authenticated: true,
      readySelector: 'main#main-content h1',
      readyText: 'Cluster Overview',
    },
    {
      key: 'nodes',
      path: '/nodes',
      authenticated: true,
      readySelector: 'main#main-content h1',
      readyText: 'Nodes',
    },
    {
      key: 'node-detail',
      path: `/nodes/${seeded.xrayNodeId}`,
      authenticated: true,
      readySelector: 'main#main-content h1',
      readyText: seeded.xrayNodeName,
    },
    {
      key: 'node-detail-telemetry',
      path: `/nodes/${seeded.xrayNodeId}?tab=telemetry`,
      authenticated: true,
      readySelector: 'main#main-content h1',
      readyText: seeded.xrayNodeName,
    },
    {
      key: 'node-detail-config',
      path: `/nodes/${seeded.xrayNodeId}?tab=core`,
      authenticated: true,
      readySelector: 'main#main-content h1',
      readyText: seeded.xrayNodeName,
    },
    {
      key: 'node-core-edit',
      path: `/nodes/${seeded.xrayNodeId}/core/edit`,
      authenticated: true,
      readySelector: 'main#main-content h1',
      readyText: 'Configure Xray',
    },
    {
      key: 'gateways',
      path: '/gateways',
      authenticated: true,
      readySelector: 'main#main-content h1',
      readyText: 'External Gateways',
    },
    {
      key: 'providers',
      path: '/providers',
      authenticated: true,
      readySelector: 'main#main-content h1',
      readyText: 'Cloud & DNS Providers',
    },
    {
      key: 'providers-new',
      path: '/providers/new',
      authenticated: true,
      readySelector: 'main#main-content h1',
      readyText: 'Add Cloud / DNS Provider',
    },
    {
      key: 'chains',
      path: '/chains',
      authenticated: true,
      readySelector: 'main#main-content h1',
      readyText: 'Chains',
    },
    {
      key: 'chain-detail',
      path: `/chains/${seeded.mixedChainId}`,
      authenticated: true,
      readySelector: '[data-testid="chain-canvas-section"]',
    },
    {
      key: 'users',
      path: '/users',
      authenticated: true,
      readySelector: 'main#main-content h1',
      readyText: 'Users & Subscriptions',
    },
    {
      key: 'user-detail',
      path: `/users/${seeded.userId}`,
      authenticated: true,
      readySelector: 'main#main-content h1',
      readyText: seeded.username,
    },
    {
      key: 'subscriptions',
      path: '/subscriptions',
      authenticated: true,
      readySelector: 'main#main-content h1',
      readyText: 'Subscriptions',
    },
    {
      key: 'alerts',
      path: '/alerts',
      authenticated: true,
      readySelector: 'main#main-content h1',
      readyText: 'Alerts & Incident Triage',
    },
    {
      key: 'node-detail-ip',
      path: `/nodes/${seeded.xrayNodeId}?tab=ip`,
      authenticated: true,
      readySelector: 'main#main-content h1',
      readyText: seeded.xrayNodeName,
    },
    {
      key: 'audit',
      path: '/audit',
      authenticated: true,
      readySelector: 'main#main-content h1',
      readyText: 'Audit Log',
    },
    {
      key: 'account',
      path: '/account',
      authenticated: true,
      readySelector: 'main#main-content h1',
      readyText: 'Account Security',
    },
    {
      key: 'admins',
      path: '/settings/admins',
      authenticated: true,
      readySelector: 'main#main-content h1',
      readyText: 'Admin Accounts',
    },
    {
      key: 'settings',
      path: '/settings',
      authenticated: true,
      readySelector: 'main#main-content h1',
      readyText: 'System Settings',
    },
  ];
}

async function waitForRouteSettled(page: Page, route: RouteSpec): Promise<void> {
  const ready = page.locator(route.readySelector).first();
  await expect(ready).toBeVisible({ timeout: 15_000 });
  if (route.readyText) {
    await expect(ready).toContainText(route.readyText);
  }
  if (route.key === 'node-detail-config') {
    await page.getByTestId('core-runtime-card').waitFor({ state: 'visible', timeout: 10_000 });
  }
  if (route.key === 'node-core-edit') {
    await page.getByRole('button', { name: 'Save & Apply' }).waitFor({ state: 'visible', timeout: 10_000 });
  }
  await page
    .locator('[aria-busy="true"]')
    .first()
    .waitFor({ state: 'detached', timeout: 5_000 })
    .catch(() => undefined);
  await page.evaluate(async () => {
    await document.fonts.ready;
  });
}

async function assertCenteredCloseButton(closeBtn: Locator, label: string): Promise<void> {
  await expect(closeBtn).toBeVisible();
  const btnBox = await closeBtn.boundingBox();
  const svgBox = await closeBtn.locator('svg').first().boundingBox();
  expect(btnBox, `${label} boundingBox should exist`).not.toBeNull();
  expect(svgBox, `${label} svg boundingBox should exist`).not.toBeNull();
  if (!btnBox || !svgBox) return;

  expect(Math.round(btnBox.width)).toBe(32);
  expect(Math.round(btnBox.height)).toBe(32);
  const btnCenterX = btnBox.x + btnBox.width / 2;
  const btnCenterY = btnBox.y + btnBox.height / 2;
  const svgCenterX = svgBox.x + svgBox.width / 2;
  const svgCenterY = svgBox.y + svgBox.height / 2;
  expect(Math.abs(svgCenterX - btnCenterX)).toBeLessThanOrEqual(1.5);
  expect(Math.abs(svgCenterY - btnCenterY)).toBeLessThanOrEqual(1.5);
}

test.describe('Visual, Responsive, Asset & Accessibility Verification', () => {
  test('Cold-cache self-hosted .woff2 fonts & zero external CDN requests', async ({
    api,
    browser,
    harness,
    resetState,
  }) => {
    await resetState();
    const baseline = await apiSeed.seedClusterBaseline(api, harness.agentAddr);

    const context = await browser.newContext({ viewport: { width: 1440, height: 900 } });
    const ctxTracker = trackContextApiRequests(context);
    const page = await context.newPage();
    const woff2Responses: Array<{ url: string; status: number; hostname: string }> = [];
    const externalRequests: string[] = [];

    page.on('request', (req: Request) => {
      const url = req.url();
      if (url.startsWith('data:') || url.startsWith('blob:')) return;
      const parsed = new URL(url);
      if (parsed.hostname !== '127.0.0.1' && parsed.hostname !== 'localhost') {
        externalRequests.push(`${req.method()} ${url}`);
      }
    });

    page.on('response', (res: Response) => {
      const url = res.url();
      if (url.includes('.woff2')) {
        const parsed = new URL(url);
        woff2Responses.push({ url, status: res.status(), hostname: parsed.hostname });
      }
    });

    try {
      await page.goto('/login');
      await expect(page.locator('h1#signin-title')).toBeVisible();

      await context.addCookies(api.toPlaywrightCookies());
      await page.goto('/');
      await expect(page.getByRole('heading', { level: 1, name: 'Cluster Overview' })).toBeVisible();
      await expect(page.getByText(baseline.node.name)).toBeVisible();
      await expect(page.getByRole('region', { name: 'Live Fleet Health' })).toBeVisible();

      // Explicitly load every self-hosted @font-face declared in global.css so browsers
      // fetch weights not currently rendered on /login or / (e.g. JetBrains Mono 400).
      const fontSpecs = [
        '600 24px "Space Grotesk"',
        '700 24px "Space Grotesk"',
        '400 14px "IBM Plex Sans"',
        '500 14px "IBM Plex Sans"',
        '600 14px "IBM Plex Sans"',
        '700 14px "IBM Plex Sans"',
        '400 13px "JetBrains Mono"',
        '500 12px "JetBrains Mono"',
      ] as const;

      const loadedFonts = await page.evaluate(async (specs) => {
        await document.fonts.ready;
        await Promise.all(specs.map((spec) => document.fonts.load(spec)));
        await document.fonts.ready;
        return {
          spaceGrotesk600: document.fonts.check('600 24px "Space Grotesk"'),
          spaceGrotesk700: document.fonts.check('700 24px "Space Grotesk"'),
          ibmPlexSans400: document.fonts.check('400 14px "IBM Plex Sans"'),
          ibmPlexSans500: document.fonts.check('500 14px "IBM Plex Sans"'),
          ibmPlexSans600: document.fonts.check('600 14px "IBM Plex Sans"'),
          ibmPlexSans700: document.fonts.check('700 14px "IBM Plex Sans"'),
          mono400: document.fonts.check('400 13px "JetBrains Mono"'),
          mono500: document.fonts.check('500 12px "JetBrains Mono"'),
        };
      }, fontSpecs);

      expect(externalRequests, 'Zero external CDN/network requests permitted').toEqual([]);
      expect(woff2Responses.length).toBeGreaterThanOrEqual(8);
      const firstStatusByUrl = new Map<string, number>();
      for (const fontRes of woff2Responses) {
        if (!firstStatusByUrl.has(fontRes.url)) {
          firstStatusByUrl.set(fontRes.url, fontRes.status);
        }
        expect([200, 304]).toContain(fontRes.status);
        expect(['127.0.0.1', 'localhost']).toContain(fontRes.hostname);
      }
      for (const [fontUrl, firstStatus] of firstStatusByUrl.entries()) {
        expect(firstStatus, `First fetch for ${fontUrl} should be HTTP 200`).toBe(200);
      }

      const fontUrls = woff2Responses.map((r) => r.url);
      expect(fontUrls.some((u) => /SpaceGrotesk-SemiBold.*\.woff2/i.test(u))).toBe(true);
      expect(fontUrls.some((u) => /SpaceGrotesk-Bold.*\.woff2/i.test(u))).toBe(true);
      expect(fontUrls.some((u) => /IBMPlexSans-Regular.*\.woff2/i.test(u))).toBe(true);
      expect(fontUrls.some((u) => /IBMPlexSans-Medium.*\.woff2/i.test(u))).toBe(true);
      expect(fontUrls.some((u) => /IBMPlexSans-SemiBold.*\.woff2/i.test(u))).toBe(true);
      expect(fontUrls.some((u) => /IBMPlexSans-Bold.*\.woff2/i.test(u))).toBe(true);
      expect(fontUrls.some((u) => /JetBrainsMono-Regular.*\.woff2/i.test(u))).toBe(true);
      expect(fontUrls.some((u) => /JetBrainsMono-Medium.*\.woff2/i.test(u))).toBe(true);

      expect(loadedFonts.spaceGrotesk600).toBe(true);
      expect(loadedFonts.spaceGrotesk700).toBe(true);
      expect(loadedFonts.ibmPlexSans400).toBe(true);
      expect(loadedFonts.ibmPlexSans500).toBe(true);
      expect(loadedFonts.ibmPlexSans600).toBe(true);
      expect(loadedFonts.ibmPlexSans700).toBe(true);
      expect(loadedFonts.mono400).toBe(true);
      expect(loadedFonts.mono500).toBe(true);
    } finally {
      await drainAndCloseContext(context, ctxTracker);
    }
  });

  test('Responsive route matrix (Desktop 1440x900, Tablet 1024x768, Mobile 390x844): 0 errors, 0 overflow, 0 external requests, 0o700 screenshots', async ({
    api,
    browser,
    harness,
    resetState,
  }) => {
    test.setTimeout(180_000);
    await resetState();
    const screenshotDir = prepareScreenshotDir();

    const baseline = await apiSeed.seedClusterBaseline(api, harness.agentAddr);
    const haproxyNode = await api.post<NodeDTO>(
      '/api/v1/nodes',
      buildHaproxyNodePayload(harness.secondaryAgentAddr, {
        name: uniqueSuffix('vis-hp'),
      }),
    );
    const mixedChain = await apiSeed.createChain(
      api,
      [
        { hop_order: 0, kind: 'node', node_id: haproxyNode.id },
        { hop_order: 1, kind: 'node', node_id: baseline.node.id, transit_family: 'ipv4' },
      ],
      {
        name: uniqueSuffix('vis-mixed-chain'),
        entry_port: 7443,
        egress_mode: 'gateway',
        gateway_id: baseline.gateway.id,
      },
    );
    await apiSeed.createProvider(api, { name: uniqueSuffix('vis-prov'), kind: 'sprintbox' });
    await apiSeed.createAlertMute(api, { node_id: baseline.node.id, preset: '1h', reason: 'Visual check' });

    const routes = buildRouteMatrix({
      xrayNodeId: baseline.node.id,
      xrayNodeName: baseline.node.name,
      haproxyNodeId: haproxyNode.id,
      haproxyNodeName: haproxyNode.name,
      mixedChainId: mixedChain.id,
      userId: baseline.user.id,
      username: baseline.user.username,
    });

    const consoleErrors: string[] = [];
    const pageErrors: string[] = [];
    const externalRequests: string[] = [];

    for (const vp of VIEWPORTS) {
      // Unauthenticated check for /login
      const unauthCtx = await browser.newContext({ viewport: { width: vp.width, height: vp.height } });
      const unauthTracker = trackContextApiRequests(unauthCtx);
      const unauthPage = await unauthCtx.newPage();
      unauthPage.on('console', (msg) => {
        if (msg.type() === 'error') {
          if (
            msg.text() ===
              'Failed to load resource: the server responded with a status of 401 (Unauthorized)' &&
            msg.location().url.endsWith('/api/v1/auth/me')
          ) {
            return;
          }
          consoleErrors.push(`[login@${vp.name}] ${msg.text()}`);
        }
      });
      unauthPage.on('pageerror', (err) => pageErrors.push(`[login@${vp.name}] ${err.message}`));
      unauthPage.on('request', (req: Request) => {
        const url = req.url();
        if (url.startsWith('data:') || url.startsWith('blob:')) return;
        const parsed = new URL(url);
        if (parsed.hostname !== '127.0.0.1' && parsed.hostname !== 'localhost') {
          externalRequests.push(`[login@${vp.name}] ${url}`);
        }
      });

      try {
        const loginRoute = routes[0]!;
        await unauthPage.goto(loginRoute.path);
        await waitForRouteSettled(unauthPage, loginRoute);

        const loginOverflow = await unauthPage.evaluate(() => ({
          scrollWidth: document.documentElement.scrollWidth,
          innerWidth: window.innerWidth,
        }));
        expect(loginOverflow.scrollWidth).toBeLessThanOrEqual(loginOverflow.innerWidth);

        await unauthPage.screenshot({
          path: path.join(screenshotDir, `${vp.name}-${loginRoute.key}.png`),
          fullPage: false,
        });
        await unauthPage.screenshot({
          path: path.join(screenshotDir, `${vp.name}-${loginRoute.key}-full.png`),
          fullPage: true,
        });
      } finally {
        await drainAndCloseContext(unauthCtx, unauthTracker);
      }

      // Authenticated routes in a single context per viewport
      const authCtx = await browser.newContext({ viewport: { width: vp.width, height: vp.height } });
      const authTracker = trackContextApiRequests(authCtx);
      await authCtx.addCookies(api.toPlaywrightCookies());
      const page = await authCtx.newPage();
      let currentRouteKey = 'init';
      const inFlightApi = new Set<Request>();

      page.on('console', (msg) => {
        if (msg.type() === 'error') {
          if (
            (currentRouteKey === 'settings' || currentRouteKey === 'settings-sub-page') &&
            msg.text() ===
              "Blocked script execution in 'about:srcdoc' because the document's frame is sandboxed and the 'allow-scripts' permission is not set."
          ) {
            return;
          }
          consoleErrors.push(`[${currentRouteKey}@${vp.name}] ${msg.text()}`);
        }
      });
      page.on('pageerror', (err) => pageErrors.push(`[${currentRouteKey}@${vp.name}] ${err.message}`));
      page.on('request', (req: Request) => {
        const url = req.url();
        if (url.includes('/api/v1/') && !url.includes('/api/v1/events/stream')) {
          inFlightApi.add(req);
        }
        if (url.startsWith('data:') || url.startsWith('blob:')) return;
        const parsed = new URL(url);
        if (parsed.hostname !== '127.0.0.1' && parsed.hostname !== 'localhost') {
          externalRequests.push(`[${currentRouteKey}@${vp.name}] ${url}`);
        }
      });
      page.on('requestfinished', (req: Request) => {
        inFlightApi.delete(req);
      });
      page.on('requestfailed', (req: Request) => {
        inFlightApi.delete(req);
      });

      try {
        for (const route of routes.filter((r) => r.authenticated)) {
          currentRouteKey = route.key;
          await authTracker.waitForDrain(3_000);
          await page.goto(route.path);
          await waitForRouteSettled(page, route);
          await expect
            .poll(() => inFlightApi.size, { timeout: 5_000 })
            .toBe(0)
            .catch(() => undefined);

          const overflow = await page.evaluate(() => ({
            scrollWidth: document.documentElement.scrollWidth,
            innerWidth: window.innerWidth,
          }));
          expect(
            overflow.scrollWidth,
            `Overflow on ${route.path} @ ${vp.name}: ${overflow.scrollWidth} > ${overflow.innerWidth}`,
          ).toBeLessThanOrEqual(overflow.innerWidth);

          // Non-overlapping SubHeaderStrip & zero duplicate InfraSubContext check on node-detail
          if (route.key === 'node-detail') {
            await expect(page.locator('nav[aria-label="Infrastructure views"]')).toHaveCount(0);
            const topBarBox = await page.locator('header').first().boundingBox();
            const breadcrumbBox = await page.locator('nav[aria-label="Breadcrumb"]').boundingBox();
            const h1Box = await page.locator('main#main-content h1').first().boundingBox();

            expect(topBarBox).not.toBeNull();
            expect(breadcrumbBox).not.toBeNull();
            expect(h1Box).not.toBeNull();
            if (topBarBox && breadcrumbBox && h1Box) {
              expect(topBarBox.y + topBarBox.height).toBeLessThanOrEqual(breadcrumbBox.y + 1);
              const overlapBreadH1 =
                breadcrumbBox.x < h1Box.x + h1Box.width &&
                breadcrumbBox.x + breadcrumbBox.width > h1Box.x &&
                breadcrumbBox.y < h1Box.y + h1Box.height &&
                breadcrumbBox.y + breadcrumbBox.height > h1Box.y;
              expect(overlapBreadH1).toBe(false);
            }
          }

          await page.screenshot({
            path: path.join(screenshotDir, `${vp.name}-${route.key}.png`),
            fullPage: false,
          });
          await page.screenshot({
            path: path.join(screenshotDir, `${vp.name}-${route.key}-full.png`),
            fullPage: true,
          });
        }
      } finally {
        await drainAndCloseContext(authCtx, authTracker);
      }
    }

    assertNoSymlinksOnPath(screenshotDir);
    const dirStat = fs.statSync(screenshotDir);
    expect(dirStat.mode & 0o777).toBe(0o700);
    expect(fs.readdirSync(screenshotDir).length).toBeGreaterThanOrEqual(18 * 3 * 2);

    expect(consoleErrors).toEqual([]);
    expect(pageErrors).toEqual([]);
    expect(externalRequests).toEqual([]);
  });

  test('Direction D tokens, legacy-style HAProxy Transport pills (zero managed noise), centered 32x32 CloseButton & prefers-reduced-motion', async ({
    api,
    browser,
    harness,
    resetState,
  }) => {
    await resetState();
    const screenshotDir = prepareScreenshotDir();

    const baseline = await apiSeed.seedClusterBaseline(api, harness.agentAddr);
    const haproxyNode = await api.post<NodeDTO>(
      '/api/v1/nodes',
      buildHaproxyNodePayload(harness.secondaryAgentAddr, {
        name: uniqueSuffix('dir-hp'),
      }),
    );
    const mixedChain = await apiSeed.createChain(
      api,
      [
        { hop_order: 0, kind: 'node', node_id: haproxyNode.id },
        { hop_order: 1, kind: 'node', node_id: baseline.node.id, transit_family: 'ipv4' },
      ],
      { name: uniqueSuffix('dir-chain'), entry_port: 7443 },
    );

    const ctx = await browser.newContext({
      viewport: { width: 1440, height: 900 },
      reducedMotion: 'reduce',
    });
    const ctxTracker = trackContextApiRequests(ctx);
    await ctx.addCookies(api.toPlaywrightCookies());
    const page = await ctx.newPage();

    try {
      await page.goto('/');
      await expect(page.getByRole('heading', { level: 1, name: 'Cluster Overview' })).toBeVisible();

      const theme = await page.evaluate(() => ({
        colorScheme: getComputedStyle(document.documentElement).colorScheme,
        bodyBg: getComputedStyle(document.body).backgroundColor,
        themeColor: document.querySelector('meta[name="theme-color"]')?.getAttribute('content'),
        reducedMotionMatch: window.matchMedia('(prefers-reduced-motion: reduce)').matches,
        skipTransition: getComputedStyle(document.querySelector('a.skip-link')!).transitionDuration,
      }));

      expect(theme.colorScheme).toBe('dark');
      expect(theme.bodyBg).toBe('rgb(11, 17, 30)');
      expect(theme.themeColor).toBe('#0B111E');
      expect(theme.reducedMotionMatch).toBe(true);
      expect(Number.parseFloat(theme.skipTransition)).toBeLessThanOrEqual(0.001);

      // Zero "L4" text on Overview and Chains views; Nodes renders legacy-style Transport pills with zero "managed" noise
      for (const routePath of ['/', '/chains', `/chains/${mixedChain.id}`]) {
        await page.goto(routePath);
        await expect(page.locator('main#main-content h1').first()).toBeVisible();
        await page
          .locator('[aria-busy="true"]')
          .first()
          .waitFor({ state: 'detached', timeout: 5_000 })
          .catch(() => undefined);
        if (routePath === `/chains/${mixedChain.id}`) {
          await expect(page.locator('[data-testid="chain-canvas-section"]')).toBeVisible();
        }
        const text = await page.locator('main#main-content').innerText();
        expect(text).not.toMatch(/\bL4\b/i);
      }

      await page.goto('/nodes');
      await expect(page.locator('main#main-content h1').first()).toBeVisible();
      await expect(page.getByRole('columnheader', { name: 'Transport' })).toBeVisible();
      await expect(
        page.locator('tr', { hasText: haproxyNode.name }).getByTestId('node-transport-l4'),
      ).toContainText('L4 · passthrough');
      await expect(
        page.locator('tr', { hasText: baseline.node.name }).getByTestId('node-transport-client'),
      ).toContainText('client');
      await expect(
        page.locator('tr', { hasText: baseline.node.name }).getByTestId('node-transport-transit'),
      ).toContainText('transit');
      const nodesText = await page.locator('main#main-content').innerText();
      expect(nodesText).not.toMatch(/\bmanaged\b/i);

      // Centered 32x32 CloseButton in CommandPalette & NotificationsCenter
      await page.keyboard.press('Control+k');
      await assertCenteredCloseButton(
        page.getByRole('button', { name: 'Close command palette' }),
        'CommandPalette CloseButton',
      );
      await page.keyboard.press('Escape');

      await page.locator('button[aria-controls="notifications-center"]').click();
      await assertCenteredCloseButton(
        page.getByRole('button', { name: 'Close notifications' }),
        'NotificationsCenter CloseButton',
      );
      await page.screenshot({
        path: path.join(screenshotDir, 'desktop-notifications-center.png'),
        fullPage: false,
      });
      await page.keyboard.press('Escape');
    } finally {
      await drainAndCloseContext(ctx, ctxTracker);
    }
  });

  test('Keyboard accessibility (Skip link, :focus-visible, NotificationsCenter Esc restore, ⌘K, mobile drawer)', async ({
    api,
    browser,
    harness,
    resetState,
  }) => {
    await resetState();
    await apiSeed.seedClusterBaseline(api, harness.agentAddr);

    // 1. Desktop keyboard navigation checks
    const desktopCtx = await browser.newContext({ viewport: { width: 1440, height: 900 } });
    const desktopTracker = trackContextApiRequests(desktopCtx);
    await desktopCtx.addCookies(api.toPlaywrightCookies());
    const page = await desktopCtx.newPage();

    try {
      await page.goto('/');
      await expect(page.getByRole('heading', { level: 1, name: 'Cluster Overview' })).toBeVisible();

      // Skip link focus + Enter
      await page.keyboard.press('Tab');
      const skipFocused = await page.evaluate(() => {
        const el = document.activeElement as HTMLElement | null;
        if (!el) return null;
        const style = getComputedStyle(el);
        return {
          className: el.className,
          text: el.textContent?.trim(),
          outlineStyle: style.outlineStyle,
          outlineColor: style.outlineColor,
        };
      });
      expect(skipFocused?.className).toContain('skip-link');
      expect(skipFocused?.text).toBe('Skip to main content');
      expect(skipFocused?.outlineStyle).not.toBe('none');
      expect(skipFocused?.outlineColor).toBe('rgb(45, 212, 191)');
      await page.keyboard.press('Enter');
      await expect(page).toHaveURL(/#main-content$/);

      // Focus-visible ring check on interactive control
      const overviewLink = page.locator('nav[aria-label="Primary rail navigation"] a[aria-label="Nodes"]');
      await overviewLink.focus();
      const focusRing = await overviewLink.evaluate((el) => {
        const s = getComputedStyle(el);
        return { style: s.outlineStyle, width: Number.parseFloat(s.outlineWidth) };
      });
      expect(focusRing.style).not.toBe('none');
      expect(focusRing.width).toBeGreaterThanOrEqual(2);

      // Bell -> NotificationsCenter -> ArrowRight tablist -> Escape restores focus to Bell
      const bellBtn = page.locator('button[aria-controls="notifications-center"]');
      await bellBtn.click();
      await expect(page.locator('#notifications-center')).toBeVisible();
      const allTab = page.locator('#notifications-center').getByRole('tab', { name: 'All' });
      await allTab.focus();
      await page.keyboard.press('ArrowRight');
      await expect(
        page.locator('#notifications-center').getByRole('tab', { name: 'Firing' }),
      ).toHaveAttribute('aria-selected', 'true');
      await page.keyboard.press('Escape');
      await expect(page.locator('#notifications-center')).toBeHidden();
      await expect(bellBtn).toBeFocused();

      // CommandPalette Control+k + Escape + Meta+k + Enter navigation
      await page.keyboard.press('Control+k');
      const palette = page.getByRole('dialog', { name: 'Command palette and search' });
      await expect(palette).toBeVisible();
      await expect(palette.locator('input[role="combobox"]')).toBeFocused();
      await page.keyboard.press('Escape');
      await expect(palette).toBeHidden();

      await page.keyboard.press('Meta+k');
      await expect(palette).toBeVisible();
      await palette.locator('input[role="combobox"]').fill('Chains');
      await expect(palette.getByRole('option', { name: /Chains/i }).first()).toBeVisible();
      await page.keyboard.press('Enter');
      await expect(page).toHaveURL(/\/chains/);

      // Create Chain navigates to /chains/new dedicated canvas; Add Node drawer Escape closes cleanly
      await page.getByRole('button', { name: 'Create Chain' }).click();
      await expect(page).toHaveURL(/\/chains\/new$/);
      await expect(page.getByTestId('chain-canvas-section')).toBeVisible();

      await page.goto('/nodes');
      await page.getByRole('button', { name: 'Add Node' }).first().click();
      await expect(page.getByRole('dialog')).toBeVisible();
      await page.keyboard.press('Escape');
      await expect(page.getByRole('dialog')).toBeHidden();
    } finally {
      await drainAndCloseContext(desktopCtx, desktopTracker);
    }

    // 2. Mobile bottom quick bar & mobile drawer (390x844)
    const mobileCtx = await browser.newContext({ viewport: { width: 390, height: 844 } });
    const mobileTracker = trackContextApiRequests(mobileCtx);
    await mobileCtx.addCookies(api.toPlaywrightCookies());
    const mobilePage = await mobileCtx.newPage();

    try {
      await mobilePage.goto('/');
      const quickBar = mobilePage.locator('nav[aria-label="Mobile quick navigation"]');
      await expect(quickBar).toBeVisible();
      await expect(quickBar.locator('a')).toHaveCount(4);

      const menuBtn = mobilePage.getByRole('button', { name: 'Open navigation menu' });
      await menuBtn.focus();
      await menuBtn.click();
      const drawer = mobilePage.locator('div[role="dialog"][aria-label="Mobile navigation"]');
      await expect(drawer).toBeVisible();
      await expect
        .poll(() =>
          mobilePage.evaluate(() => {
            const dlg = document.querySelector('div[role="dialog"][aria-label="Mobile navigation"]');
            return Boolean(dlg && dlg.contains(document.activeElement));
          }),
        )
        .toBe(true);
      await mobilePage.keyboard.press('Escape');
      await expect(drawer).toBeHidden();
      await expect(menuBtn).toBeFocused();
    } finally {
      await drainAndCloseContext(mobileCtx, mobileTracker);
    }
  });
});
