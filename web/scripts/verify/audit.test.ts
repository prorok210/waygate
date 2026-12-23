import assert from 'node:assert/strict';
import { after, before, test } from 'node:test';
import { chromium, type Browser, type Page } from '@playwright/test';
import { auditPage } from './audit.ts';
import { diffLayout, diffViolations } from './diff.ts';
import { resolveChromiumExecutablePath } from './run.ts';

let browser: Browser;
let page: Page;

before(async () => {
  const executablePath = resolveChromiumExecutablePath();
  browser = await chromium.launch({
    headless: true,
    ...(executablePath ? { executablePath } : {}),
  });
  page = await browser.newPage({ viewport: { width: 390, height: 844 } });
});

after(async () => {
  await browser?.close();
});

const fixture = (height: number, notification: boolean, offset = 0) => `<!doctype html><html><body>
<style>body{margin:0}header{display:flex;gap:8px}button{display:flex;align-items:center;justify-content:center;width:40px;height:${height}px;padding:0;border:0}svg{display:block;width:20px;height:20px;transform:translateY(${offset}px)}</style>
<header><button aria-label="Sidebar"><svg class="lucide lucide-panel-right"><path d="M1 1h18v18H1z"/></svg></button>
${notification ? '<button aria-label="Notifications"><svg class="lucide lucide-bell"><path d="M2 2h16v16H2z"/></svg></button>' : ''}</header>
</body></html>`;

test('reports taller sidebar control and missing neighboring notification icon', async () => {
  await page.setContent(fixture(40, true));
  const base = await page.evaluate(auditPage, null);
  await page.setContent(fixture(56, false));
  const head = await page.evaluate(auditPage, null);
  const changes = diffLayout(base, head);
  assert.ok(
    changes.some(
      (c) => c.kind === 'resized' && c.title.includes('Sidebar') && c.title.includes('40×40 → 40×56'),
    ),
  );
  assert.ok(changes.some((c) => c.kind === 'removed' && c.title.includes('Notifications')));
  assert.ok(changes.some((c) => c.kind === 'removed' && c.title.includes('icon:bell')));
});

test('detects an off-center icon inside an icon-only control', async () => {
  await page.setContent(fixture(40, true));
  const base = await page.evaluate(auditPage, null);
  assert.equal(base.violations.filter((v) => v.rule === 'icon-off-center').length, 0);
  await page.setContent(fixture(40, true, 5));
  const head = await page.evaluate(auditPage, null);
  const violations = diffViolations(base, head);
  assert.ok(
    violations.introduced.some((v) => v.title.includes('icon-off-center') && v.title.includes('Sidebar')),
  );
});

test('a clipped menu label does not turn an icon-and-text link into an icon-only control', async () => {
  await page.setContent(`<!doctype html><html><body>
    <div style="width:48px;overflow:hidden">
      <a href="/" style="display:flex;align-items:center;gap:64px;width:280px;height:44px">
        <svg style="width:20px;height:20px;flex:none"><path d="M1 1h18v18H1z"/></svg>
        <span>Overview</span>
      </a>
    </div>
  </body></html>`);
  const audit = await page.evaluate(auditPage, null);
  assert.equal(audit.violations.filter((v) => v.rule === 'icon-off-center').length, 0);
});

test('hidden accessibility labels do not exempt an off-center icon-only control', async () => {
  for (const hidden of ['display:none', 'position:absolute;width:1px;height:1px;overflow:hidden']) {
    await page.setContent(`<!doctype html><html><body>
      <button aria-label="Menu" style="display:flex;align-items:center;justify-content:start;width:80px;height:44px">
        <svg style="width:20px;height:20px"><path d="M1 1h18v18H1z"/></svg>
        <span style="${hidden}">Menu</span>
      </button>
    </body></html>`);
    const audit = await page.evaluate(auditPage, null);
    assert.ok(
      audit.violations.some((v) => v.rule === 'icon-off-center'),
      hidden,
    );
  }
});

test('detects text clipped by an ancestor or inside an element that also has an icon child', async () => {
  await page.setContent(`<!doctype html><html><body style="margin:0">
    <div style="width:60px;overflow:hidden;white-space:nowrap">
      <span>Very long cluster heading label</span>
    </div>
    <button style="display:inline-flex;align-items:center;gap:4px;width:64px;overflow:hidden;white-space:nowrap">
      <svg style="width:16px;height:16px;flex:none"><path d="M1 1h14v14H1z"/></svg>
      Apply configuration changes
    </button>
  </body></html>`);
  const audit = await page.evaluate(auditPage, null);
  const clipped = audit.violations.filter((v) => v.rule === 'text-clipped');
  assert.ok(clipped.some((v) => v.key.includes('Very long cluster heading')));
  assert.ok(clipped.some((v) => v.key.includes('Apply configuration changes')));
});

test('detects horizontal page overflow and broken images', async () => {
  await page.setContent(`<!doctype html><html><body style="margin:0">
    <div style="width:520px;height:40px"><span>Wide overflow box</span></div>
    <img src="data:image/png;base64,invalid" alt="Broken diagram" style="width:40px;height:40px" />
  </body></html>`);
  await page.waitForTimeout(50);
  const audit = await page.evaluate(auditPage, null);
  assert.ok(audit.violations.some((v) => v.rule === 'page-overflow-x'));
  assert.ok(audit.violations.some((v) => v.rule === 'broken-image'));
});

test('viewportOnly excludes elements below the viewport when auditing modal states', async () => {
  await page.setContent(`<!doctype html><html><body style="margin:0">
    <div style="height:200px"><span>Visible card</span></div>
    <div style="margin-top:1200px"><span>Offscreen footer</span></div>
  </body></html>`);
  const full = await page.evaluate(auditPage, { viewportOnly: false });
  const viewport = await page.evaluate(auditPage, { viewportOnly: true });
  assert.ok(full.elements.some((el) => el.key.includes('Offscreen footer')));
  assert.ok(!viewport.elements.some((el) => el.key.includes('Offscreen footer')));
  assert.ok(viewport.elements.some((el) => el.key.includes('Visible card')));
});

test('detects desktop table horizontal overflow at >= 1024px', async () => {
  await page.setViewportSize({ width: 1440, height: 900 });
  await page.setContent(`<!doctype html><html><body style="margin:0">
    <section><h2>Configured Chains</h2>
      <div class="waygate-table-scroll" style="width:600px;overflow-x:auto">
        <table style="width:900px"><thead><tr><th>Name</th></tr></thead><tbody><tr><td>eu-main</td></tr></tbody></table>
      </div>
    </section>
  </body></html>`);
  const audit = await page.evaluate(auditPage, null);
  assert.ok(
    audit.violations.some((v) => v.rule === 'table-overflow-x' && v.key.includes('Configured Chains')),
  );
  await page.setViewportSize({ width: 390, height: 844 });
});

test('detects mobile touch targets smaller than 36px while ignoring inline links', async () => {
  await page.setViewportSize({ width: 390, height: 844 });
  await page.setContent(`<!doctype html><html><body style="margin:0">
    <button style="width:28px;height:28px">Small</button>
    <button style="width:44px;height:36px">Valid</button>
    <p><a href="/docs" style="display:inline;font-size:12px">inline link</a></p>
  </body></html>`);
  const audit = await page.evaluate(auditPage, null);
  const small = audit.violations.filter((v) => v.rule === 'touch-target-small');
  assert.ok(small.some((v) => v.key.includes('Small')));
  assert.ok(!small.some((v) => v.key.includes('Valid')));
  assert.ok(!small.some((v) => v.key.includes('inline link')));
});
