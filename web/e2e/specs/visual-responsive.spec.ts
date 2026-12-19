import type { Request, Response } from '@playwright/test';
import {
  apiSeed,
  drainAndCloseContext,
  expect,
  test,
  trackContextApiRequests,
} from '../fixtures/waygated-harness';

interface SmokeRoute {
  path: string;
  authenticated: boolean;
  readySelector: string;
  readyText: string;
}

const SMOKE_ROUTES: ReadonlyArray<SmokeRoute> = [
  { path: '/login', authenticated: false, readySelector: 'h1#signin-title', readyText: 'waygate' },
  { path: '/', authenticated: true, readySelector: 'main#main-content h1', readyText: 'Cluster Overview' },
  { path: '/nodes', authenticated: true, readySelector: 'main#main-content h1', readyText: 'Nodes' },
  { path: '/chains', authenticated: true, readySelector: 'main#main-content h1', readyText: 'Chains' },
  {
    path: '/users',
    authenticated: true,
    readySelector: 'main#main-content h1',
    readyText: 'Users & Subscriptions',
  },
  {
    path: '/subscriptions',
    authenticated: true,
    readySelector: 'main#main-content h1',
    readyText: 'Subscriptions',
  },
  {
    path: '/alerts',
    authenticated: true,
    readySelector: 'main#main-content h1',
    readyText: 'Alerts & Incident Triage',
  },
  {
    path: '/settings',
    authenticated: true,
    readySelector: 'main#main-content h1',
    readyText: 'System Settings',
  },
];

const VIEWPORTS = [
  { name: 'desktop', width: 1440, height: 900 },
  { name: 'mobile', width: 390, height: 844 },
] as const;

test.describe('Visual, Self-Hosted Assets & Responsive Smoke', () => {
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
        return specs.every((spec) => document.fonts.check(spec));
      }, fontSpecs);

      expect(externalRequests, 'Zero external CDN/network requests permitted').toEqual([]);
      expect(woff2Responses.length).toBeGreaterThanOrEqual(8);
      for (const fontRes of woff2Responses) {
        expect([200, 304]).toContain(fontRes.status);
        expect(['127.0.0.1', 'localhost']).toContain(fontRes.hostname);
      }
      expect(loadedFonts).toBe(true);
    } finally {
      await drainAndCloseContext(context, ctxTracker);
    }
  });

  test('Live-backend responsive smoke across key routes on desktop and mobile: 0 errors, 0 overflow, 0 external requests', async ({
    api,
    browser,
    harness,
    resetState,
  }) => {
    await resetState();
    await apiSeed.seedClusterBaseline(api, harness.agentAddr);

    const consoleErrors: string[] = [];
    const pageErrors: string[] = [];
    const externalRequests: string[] = [];

    for (const vp of VIEWPORTS) {
      const unauthCtx = await browser.newContext({ viewport: { width: vp.width, height: vp.height } });
      const unauthTracker = trackContextApiRequests(unauthCtx);
      const unauthPage = await unauthCtx.newPage();
      unauthPage.on('pageerror', (err) => pageErrors.push(`[login@${vp.name}] ${err.message}`));
      try {
        await unauthPage.goto('/login');
        await expect(unauthPage.locator('h1#signin-title')).toContainText('waygate');
        const overflow = await unauthPage.evaluate(
          () => document.documentElement.scrollWidth - window.innerWidth,
        );
        expect(overflow, `Overflow on /login @ ${vp.name}`).toBeLessThanOrEqual(0);
      } finally {
        await drainAndCloseContext(unauthCtx, unauthTracker);
      }

      const authCtx = await browser.newContext({ viewport: { width: vp.width, height: vp.height } });
      const authTracker = trackContextApiRequests(authCtx);
      await authCtx.addCookies(api.toPlaywrightCookies());
      const page = await authCtx.newPage();
      let currentPath = '/';
      page.on('console', (msg) => {
        if (msg.type() !== 'error') return;
        if (
          currentPath === '/settings' &&
          msg.text().includes("Blocked script execution in 'about:srcdoc'")
        ) {
          return;
        }
        consoleErrors.push(`[${currentPath}@${vp.name}] ${msg.text()}`);
      });
      page.on('pageerror', (err) => pageErrors.push(`[${currentPath}@${vp.name}] ${err.message}`));
      page.on('request', (req: Request) => {
        const url = req.url();
        if (url.startsWith('data:') || url.startsWith('blob:')) return;
        const parsed = new URL(url);
        if (parsed.hostname !== '127.0.0.1' && parsed.hostname !== 'localhost') {
          externalRequests.push(`[${currentPath}@${vp.name}] ${url}`);
        }
      });

      try {
        for (const route of SMOKE_ROUTES.filter((r) => r.authenticated)) {
          currentPath = route.path;
          await authTracker.waitForDrain(3_000);
          await page.goto(route.path);
          await expect(page.locator(route.readySelector).first()).toContainText(route.readyText, {
            timeout: 15_000,
          });
          const overflow = await page.evaluate(
            () => document.documentElement.scrollWidth - window.innerWidth,
          );
          expect(overflow, `Overflow on ${route.path} @ ${vp.name}`).toBeLessThanOrEqual(0);
        }
      } finally {
        await drainAndCloseContext(authCtx, authTracker);
      }
    }

    expect(consoleErrors).toEqual([]);
    expect(pageErrors).toEqual([]);
    expect(externalRequests).toEqual([]);
  });
});
