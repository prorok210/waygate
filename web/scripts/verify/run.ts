import { execFileSync, spawn } from 'node:child_process';
import {
  existsSync,
  mkdirSync,
  mkdtempSync,
  readdirSync,
  readFileSync,
  realpathSync,
  rmSync,
  symlinkSync,
  writeFileSync,
} from 'node:fs';
import { createServer } from 'node:net';
import { homedir, tmpdir } from 'node:os';
import { join, resolve } from 'node:path';
import { setTimeout as delay } from 'node:timers/promises';
import { fileURLToPath } from 'node:url';
import { chromium, type Browser, type Page } from '@playwright/test';
import { PNG } from 'pngjs';
import { auditPage, type PageAudit, type Violation } from './audit.ts';
import {
  diffLayout,
  diffViolations,
  mergeFindings,
  pixelFindings,
  shortHash,
  type Change,
  type Finding,
} from './diff.ts';
import { git, repoRoot, stampPath, uiFingerprint, verifyDir, writeStamp, type Stamp } from './git.ts';
import { beforeAfter, diffPixels } from './pixels.ts';
import {
  scenarios,
  themes,
  viewports,
  type Scenario,
  type ThemeName,
  type ViewportName,
} from './scenarios.ts';

const normalise = (text: string) => text.replace(/127\.0\.0\.1:\d+/g, 'localhost:PORT');
const EMPTY_AUDIT: PageAudit = { elements: [], violations: [], docWidth: 0, docHeight: 0 };

function resolveVerifyConcurrency(): number {
  const raw = Number.parseInt(process.env.VERIFY_CONCURRENCY ?? '4', 10);
  return Number.isFinite(raw) && raw >= 1 ? Math.min(raw, 8) : 4;
}

async function mapPool<T, R>(
  items: readonly T[],
  concurrency: number,
  fn: (item: T, index: number) => Promise<R>,
): Promise<R[]> {
  const results = new Array<R>(items.length);
  let nextIdx = 0;
  const workers = Array.from({ length: Math.min(concurrency, items.length) }, async () => {
    while (true) {
      const idx = nextIdx++;
      if (idx >= items.length) return;
      results[idx] = await fn(items[idx]!, idx);
    }
  });
  await Promise.all(workers);
  return results;
}

interface Report {
  fingerprint: string;
  base: Stamp['base'];
  createdAt: string;
  complete: boolean;
  auditOnly?: boolean;
  changes: Change[];
  accepted: Stamp['accepted'];
  preexisting: { scenario: string; violations: Violation[] }[];
  fixed: { scenario: string; violations: Violation[] }[];
}

function findLatestChromiumInDir(browsersDir: string): string | undefined {
  if (!existsSync(browsersDir)) return undefined;
  let entries;
  try {
    entries = readdirSync(browsersDir, { withFileTypes: true });
  } catch {
    return undefined;
  }

  const sortByRevisionDesc = (prefix: string): string[] =>
    entries
      .filter((entry) => entry.isDirectory() && entry.name.startsWith(prefix))
      .map((entry) => {
        const rev = Number.parseInt(entry.name.slice(prefix.length), 10);
        return { name: entry.name, rev: Number.isFinite(rev) ? rev : 0 };
      })
      .sort((a, b) => b.rev - a.rev)
      .map((item) => item.name);

  const headlessShellCandidates = [
    ['chrome-headless-shell-mac-arm64', 'chrome-headless-shell'],
    ['chrome-headless-shell-mac-x64', 'chrome-headless-shell'],
    ['chrome-headless-shell-linux', 'chrome-headless-shell'],
    ['chrome-headless-shell-linux64', 'chrome-headless-shell'],
  ];
  for (const dirName of sortByRevisionDesc('chromium_headless_shell-')) {
    for (const segments of headlessShellCandidates) {
      const candidate = join(browsersDir, dirName, ...segments);
      if (existsSync(candidate)) return candidate;
    }
  }

  const fullBrowserCandidates = [
    ['chrome-mac-arm64', 'Google Chrome for Testing.app', 'Contents', 'MacOS', 'Google Chrome for Testing'],
    ['chrome-mac-x64', 'Google Chrome for Testing.app', 'Contents', 'MacOS', 'Google Chrome for Testing'],
    ['chrome-mac', 'Chromium.app', 'Contents', 'MacOS', 'Chromium'],
    ['chrome-linux', 'chrome'],
    ['chrome-linux64', 'chrome'],
  ];
  for (const dirName of sortByRevisionDesc('chromium-')) {
    for (const segments of fullBrowserCandidates) {
      const candidate = join(browsersDir, dirName, ...segments);
      if (existsSync(candidate)) return candidate;
    }
  }
  return undefined;
}

export function resolveChromiumExecutablePath(): string | undefined {
  const envPath = process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH?.trim();
  if (envPath && existsSync(envPath)) return envPath;

  try {
    const defaultPath = chromium.executablePath();
    if (defaultPath && existsSync(defaultPath)) return defaultPath;
  } catch {
    // Fall back to Playwright cache discovery.
  }

  const searchDirs = [
    process.env.PLAYWRIGHT_BROWSERS_PATH?.trim(),
    join(homedir(), 'Library', 'Caches', 'ms-playwright'),
    join(homedir(), '.cache', 'ms-playwright'),
  ].filter((dir): dir is string => Boolean(dir));

  for (const dir of searchDirs) {
    const found = findLatestChromiumInDir(dir);
    if (found) return found;
  }
  return undefined;
}

/** Reads scenario names defined in `base` worktree; `undefined` when `scenarios.ts` did not exist yet. */
export function readBaseScenarioNames(worktreeDir: string): Set<string> | undefined {
  const file = join(worktreeDir, 'web', 'scripts', 'verify', 'scenarios.ts');
  if (!existsSync(file)) return undefined;
  const source = readFileSync(file, 'utf8');
  return new Set([...source.matchAll(/\bname\s*:\s*['"]([^'"]+)['"]/g)].map((match) => match[1]!));
}

function runAccept(args: string[], reportPath: string): void {
  if (!existsSync(reportPath)) throw new Error('Run npm --prefix web run verify:ui first');
  const report = JSON.parse(readFileSync(reportPath, 'utf8')) as Report;
  if (!report.complete || report.auditOnly) {
    throw new Error('Partial --only or --audit-only runs cannot authorize a commit. Run full verify:ui.');
  }
  if (
    report.fingerprint !== uiFingerprint('worktree') ||
    report.base.sha !== git(['rev-parse', `${report.base.ref}^{commit}`])
  ) {
    throw new Error('Code or base ref changed after verification. Re-run verify:ui.');
  }
  for (const arg of args) {
    const split = arg.indexOf('=');
    const id = arg.slice(0, split);
    const reason = arg.slice(split + 1).trim();
    const change = report.changes.find((c) => c.id === id);
    if (split < 1 || !change || reason.length < 10 || /[\r\n]/.test(reason)) {
      throw new Error(
        `Provide an individual 'ID=reason from task' (>=10 chars); unknown ID or 'all' is forbidden: ${arg}`,
      );
    }
    report.accepted = report.accepted.filter((a) => a.id !== id);
    report.accepted.push({ id, title: change.title, reason });
  }
  writeFileSync(reportPath, JSON.stringify(report, null, 2));
  finalizeReport(report, verifyDir());
}

async function runAuditOnly(
  selected: Scenario[],
  only: string[] | undefined,
  dir: string,
  reportPath: string,
) {
  const fingerprint = uiFingerprint('worktree');
  const headSha = git(['rev-parse', '--verify', 'HEAD^{commit}']);
  mkdirSync(dir, { recursive: true });
  const images = join(dir, 'images');
  rmSync(images, { recursive: true, force: true });
  mkdirSync(images, { recursive: true });

  let browser: Browser | undefined;
  let stopServer: (() => void) | undefined;
  let cleaned = false;

  const cleanup = async () => {
    if (cleaned) return;
    cleaned = true;
    try {
      await browser?.close();
    } catch {
      /* ignore browser shutdown errors */
    }
    try {
      stopServer?.();
    } catch {
      /* ignore server shutdown errors */
    }
  };

  const onSignal = (signal: NodeJS.Signals) => {
    void cleanup().finally(() => process.exit(signal === 'SIGINT' ? 130 : 143));
  };
  process.once('SIGINT', onSignal);
  process.once('SIGTERM', onSignal);

  try {
    const headServer = await startServer(join(repoRoot(), 'web'), join(dir, 'head-server.log'));
    stopServer = headServer.stop;
    const executablePath = resolveChromiumExecutablePath();
    browser = await chromium.launch({
      headless: true,
      ...(executablePath ? { executablePath } : {}),
      args: ['--disable-gpu'],
    });

    const tasks = selected.flatMap((scenario) =>
      (scenario.viewports ?? (Object.keys(viewports) as ViewportName[])).flatMap((viewport) =>
        themes.map((theme) => ({ scenario, viewport, theme, name: `${scenario.name}-${viewport}-${theme}` })),
      ),
    );
    const activeBrowser = browser;
    const perScenario = await mapPool(
      tasks,
      resolveVerifyConcurrency(),
      async ({ scenario, viewport, theme, name }) => {
        console.log(`Auditing ${name}`);
        const head = await capture(activeBrowser, headServer.url, scenario, viewport, theme);
        writeFileSync(join(images, `${name}-head.png`), head.png);
        writeFileSync(
          join(dir, `${name}.json`),
          JSON.stringify({ head: head.audit, errors: head.errors }, null, 2),
        );

        const violations = diffViolations(EMPTY_AUDIT, head.audit);
        const findings: Finding[] = [
          ...violations.introduced,
          ...[...new Set(head.errors)].map((error): Finding => ({
            id: shortHash('console', error),
            kind: 'console',
            title: `ERROR: ${error}`,
            detail: error,
          })),
        ];
        return { scenario: name, findings };
      },
    );

    const report: Report = {
      fingerprint,
      base: { ref: 'HEAD', sha: headSha },
      createdAt: new Date().toISOString(),
      complete: !only,
      auditOnly: true,
      changes: mergeFindings(perScenario),
      accepted: [],
      preexisting: [],
      fixed: [],
    };
    writeFileSync(reportPath, JSON.stringify(report, null, 2));
    finalizeAuditOnlyReport(report, dir, perScenario.length);
  } finally {
    process.off('SIGINT', onSignal);
    process.off('SIGTERM', onSignal);
    await cleanup();
  }
}

function finalizeAuditOnlyReport(report: Report, dir: string, totalRuns: number): void {
  const lines = [
    '# UI verification (audit-only)',
    '',
    `HEAD: ${report.base.sha.slice(0, 8)}. Fingerprint: ${report.fingerprint}. Scenarios audited: ${totalRuns}.`,
    '',
    `Violations / runtime errors: ${report.changes.length}.`,
    '',
  ];
  for (const change of report.changes) {
    lines.push(`## ${change.id} — ${change.title}`, '', ...change.details.map((d) => `- ${d}`), '');
  }
  writeFileSync(join(dir, 'report.md'), lines.join('\n'));
  console.log(
    `\n${report.changes.length ? 'FAIL' : 'PASS'} (audit-only): ${report.changes.length} issue(s) across ${totalRuns} scenario run(s). .verify/report.md`,
  );
  for (const change of report.changes) console.log(`  ${change.id} ${change.title}`);
  if (report.changes.length > 0) {
    process.exitCode = 1;
  }
}

async function runVerify(args: string[], dir: string, reportPath: string): Promise<void> {
  const unknown = args.filter(
    (arg, i) =>
      !['--base', '--only', '--audit-only'].includes(arg) &&
      !['--base', '--only'].includes(args[i - 1] ?? ''),
  );
  if (unknown.length) throw new Error(`Unknown arguments: ${unknown.join(' ')}`);

  const auditOnly = args.includes('--audit-only');
  const only = args.includes('--only') ? args[args.indexOf('--only') + 1]?.split(',') : undefined;
  if (args.includes('--only') && (!only || only.some((name) => name.startsWith('-')))) {
    throw new Error('Specify comma-separated scenario names after --only');
  }
  if (only?.some((name) => !scenarios.some((scenario) => scenario.name === name))) {
    throw new Error('Unknown scenario passed to --only');
  }
  const selected = scenarios.filter((s) => !only || only.includes(s.name));
  if (!selected.length) throw new Error('No scenarios selected');

  if (auditOnly) {
    await runAuditOnly(selected, only, dir, reportPath);
    return;
  }

  const baseRef = args.includes('--base') ? args[args.indexOf('--base') + 1] : 'HEAD';
  if (!baseRef || baseRef.startsWith('-')) throw new Error('Specify a commit or ref after --base');

  const fingerprint = uiFingerprint('worktree');
  const sha = git(['rev-parse', '--verify', `${baseRef}^{commit}`]);
  mkdirSync(dir, { recursive: true });
  rmSync(stampPath(), { force: true });
  rmSync(reportPath, { force: true });
  const images = join(dir, 'images');
  rmSync(images, { recursive: true, force: true });
  mkdirSync(images);

  const temp = mkdtempSync(join(tmpdir(), 'waygate-verify-'));
  const worktree = join(temp, 'base');
  let browser: Browser | undefined;
  const stopServers: (() => void)[] = [];
  let cleaned = false;

  const cleanup = async () => {
    if (cleaned) return;
    cleaned = true;
    try {
      await browser?.close();
    } catch {
      /* ignore browser shutdown errors */
    }
    for (const stop of stopServers) {
      try {
        stop();
      } catch {
        /* ignore server shutdown errors */
      }
    }
    if (existsSync(worktree)) {
      try {
        git(['worktree', 'remove', '--force', worktree]);
      } catch {
        /* fallback to rmSync */
      }
    }
    rmSync(temp, { recursive: true, force: true });
  };

  const onSignal = (signal: NodeJS.Signals) => {
    void cleanup().finally(() => process.exit(signal === 'SIGINT' ? 130 : 143));
  };
  process.once('SIGINT', onSignal);
  process.once('SIGTERM', onSignal);

  try {
    git(['worktree', 'add', '--detach', worktree, sha]);
    const baseScenarioNames = readBaseScenarioNames(worktree);
    const headLock = join(repoRoot(), 'web', 'package-lock.json');
    const baseLock = join(worktree, 'web', 'package-lock.json');
    const headNodeModules = join(repoRoot(), 'web', 'node_modules');
    const lockMatches =
      existsSync(headNodeModules) &&
      existsSync(headLock) &&
      existsSync(baseLock) &&
      readFileSync(headLock).equals(readFileSync(baseLock));
    if (lockMatches) {
      console.log(`Base ${baseRef} (${sha.slice(0, 8)}). Reusing matching node_modules.`);
      const baseNodeModules = join(worktree, 'web', 'node_modules');
      mkdirSync(baseNodeModules, { recursive: true });
      for (const entry of readdirSync(headNodeModules)) {
        if (entry === '.vite' || entry === '.vite-temp' || entry === '.cache') continue;
        symlinkSync(join(headNodeModules, entry), join(baseNodeModules, entry));
      }
    } else {
      console.log(`Base ${baseRef} (${sha.slice(0, 8)}). Installing base dependencies...`);
      execFileSync('npm', ['ci', '--ignore-scripts', '--prefer-offline'], {
        cwd: join(worktree, 'web'),
        stdio: 'inherit',
        timeout: 180_000,
      });
    }
    const baseServer = await startServer(join(worktree, 'web'), join(dir, 'base-server.log'));
    stopServers.push(baseServer.stop);
    const headServer = await startServer(join(repoRoot(), 'web'), join(dir, 'head-server.log'));
    stopServers.push(headServer.stop);
    const executablePath = resolveChromiumExecutablePath();
    browser = await chromium.launch({
      headless: true,
      ...(executablePath ? { executablePath } : {}),
      args: ['--disable-gpu'],
    });

    const tasks = selected.flatMap((scenario) => {
      const isNewScenario = baseScenarioNames !== undefined && !baseScenarioNames.has(scenario.name);
      return (scenario.viewports ?? (Object.keys(viewports) as ViewportName[])).flatMap((viewport) =>
        themes.map((theme) => ({
          scenario,
          viewport,
          theme,
          isNewScenario,
          name: `${scenario.name}-${viewport}-${theme}`,
        })),
      );
    });

    const activeBrowser = browser;
    const taskResults = await mapPool(
      tasks,
      resolveVerifyConcurrency(),
      async ({ scenario, viewport, theme, isNewScenario, name }) => {
        console.log(`Checking ${name}`);
        const [base, head] = await Promise.all([
          captureBase(activeBrowser, baseServer.url, scenario, viewport, theme, isNewScenario),
          capture(activeBrowser, headServer.url, scenario, viewport, theme),
        ]);
        writeFileSync(join(images, `${name}-head.png`), head.png);

        if (!base) {
          const violations = diffViolations(EMPTY_AUDIT, head.audit);
          const findings: Finding[] = [
            {
              id: shortHash('new-scenario', name),
              kind: 'added',
              title: `NEW SCENARIO ${name}: absent in base`,
              detail: `Inspect images/${name}-head.png manually and accept this new scenario`,
            },
            ...violations.introduced,
            ...[...new Set(head.errors)].map((error): Finding => ({
              id: shortHash('console', error),
              kind: 'console',
              title: `ERROR: ${error}`,
              detail: error,
            })),
          ];
          writeFileSync(join(dir, `${name}.json`), JSON.stringify({ base: null, head: head.audit }, null, 2));
          return {
            scenarioEntry: { scenario: name, findings },
            preexistingEntry: null as { scenario: string; violations: Violation[] } | null,
            fixedEntry: null as { scenario: string; violations: Violation[] } | null,
          };
        }

        writeFileSync(join(images, `${name}-base.png`), base.png);
        const findings = diffLayout(base.audit, head.audit);
        const violations = diffViolations(base.audit, head.audit);
        findings.push(...violations.introduced);
        for (const error of new Set(head.errors.filter((e) => !base.errors.includes(e)))) {
          findings.push({
            id: shortHash('console', error),
            kind: 'console',
            title: `ERROR: ${error}`,
            detail: error,
          });
        }
        const pixels = diffPixels(base.png, head.png);
        if (pixels.changed > 0) {
          writeFileSync(join(images, `${name}-diff.png`), PNG.sync.write(pixels.diff));
          findings.push(...pixelFindings(name, head.audit, pixels.regions));
        }
        for (const finding of findings) {
          if (finding.base || finding.head) {
            writeFileSync(
              join(images, `${finding.id}-${name}.png`),
              beforeAfter(base.png, head.png, finding.base, finding.head),
            );
          }
        }
        writeFileSync(
          join(dir, `${name}.json`),
          JSON.stringify({ base: base.audit, head: head.audit }, null, 2),
        );
        return {
          scenarioEntry: { scenario: name, findings },
          preexistingEntry: { scenario: name, violations: violations.preexisting },
          fixedEntry: { scenario: name, violations: violations.fixed },
        };
      },
    );

    const perScenario = taskResults.map((r) => r.scenarioEntry);
    const preexisting = taskResults
      .map((r) => r.preexistingEntry)
      .filter((entry): entry is { scenario: string; violations: Violation[] } => entry !== null);
    const fixed = taskResults
      .map((r) => r.fixedEntry)
      .filter((entry): entry is { scenario: string; violations: Violation[] } => entry !== null);

    if (fingerprint !== uiFingerprint('worktree')) {
      throw new Error('Code changed during verification. Results are stale.');
    }
    const report: Report = {
      fingerprint,
      base: { ref: baseRef, sha },
      createdAt: new Date().toISOString(),
      complete: !only,
      changes: mergeFindings(perScenario),
      accepted: [],
      preexisting,
      fixed,
    };
    writeFileSync(reportPath, JSON.stringify(report, null, 2));
    finalizeReport(report, dir);
  } finally {
    process.off('SIGINT', onSignal);
    process.off('SIGTERM', onSignal);
    await cleanup();
  }
}

function finalizeReport(report: Report, dir: string): void {
  const pending = report.changes.filter((c) => !report.accepted.some((a) => a.id === c.id));
  const lines = [
    '# UI verification',
    '',
    `Base: ${report.base.ref} (${report.base.sha.slice(0, 8)}). Fingerprint: ${report.fingerprint}.`,
    '',
    `Changes: ${report.changes.length}; pending review: ${pending.length}.`,
    '',
    '**Left is base, right is head.** Do not accept changes outside task scope.',
    '',
  ];
  for (const change of report.changes) {
    const accepted = report.accepted.find((a) => a.id === change.id);
    lines.push(
      `## ${change.id} — ${change.title}`,
      '',
      accepted ? `Accepted: ${accepted.reason}` : '**Needs decision**',
      '',
      ...change.details.map((d) => `- ${d}`),
      '',
    );
    const crops = change.crops.filter((c) => c.base || c.head);
    for (const crop of crops) {
      lines.push(`![Before / after (${crop.scenario})](images/${change.id}-${crop.scenario}.png)`, '');
    }
  }
  lines.push('## Pre-existing violations (not introduced by this change)', '');
  for (const { scenario, violations } of report.preexisting) {
    for (const v of violations) lines.push(`- ${scenario}: ${v.rule}: ${v.key} — ${v.message}`);
  }
  lines.push('', '## Fixed violations', '');
  for (const { scenario, violations } of report.fixed) {
    for (const v of violations) lines.push(`- ${scenario}: ${v.rule}: ${v.key}`);
  }
  writeFileSync(join(dir, 'report.md'), lines.join('\n'));
  console.log(`\n${pending.length ? 'FAIL' : 'PASS'}: ${pending.length} pending. .verify/report.md`);
  for (const change of pending) console.log(`  ${change.id} ${change.title}`);
  if (pending.length) {
    console.log(
      "Fix unintended changes. Accept intended ones individually: npm --prefix web run verify:ui -- accept 'ID=reason from task'.",
    );
    process.exitCode = 1;
  } else if (report.complete) {
    const value: Stamp = {
      fingerprint: report.fingerprint,
      base: report.base,
      accepted: report.accepted,
      createdAt: report.createdAt,
    };
    writeStamp(value);
    console.log('Fresh verification stamp written to web/.verify/stamp.json');
  }
}

async function captureBase(
  browser: Browser,
  url: string,
  scenario: Scenario,
  viewport: ViewportName,
  theme: ThemeName,
  isNewScenario: boolean,
) {
  if (!isNewScenario || !scenario.steps) {
    return capture(browser, url, scenario, viewport, theme);
  }
  try {
    return await capture(browser, url, scenario, viewport, theme, 5_000);
  } catch {
    return undefined;
  }
}

async function waitForDocumentSettled(page: Page, timeoutMs = 15_000): Promise<void> {
  await page
    .waitForFunction(
      () => {
        if (!document.querySelector('main')) return false;
        if (document.querySelector('[aria-busy="true"]')) return false;
        if (document.querySelector('.animate-shimmer')) return false;
        return true;
      },
      undefined,
      { timeout: timeoutMs },
    )
    .catch(() => undefined);
}

async function capture(
  browser: Browser,
  url: string,
  scenario: Scenario,
  viewport: ViewportName,
  theme: ThemeName,
  stepTimeoutMs?: number,
) {
  const effectiveTheme: ThemeName = scenario.theme ?? theme;
  const effectiveLocale = scenario.locale ?? 'en';
  const context = await browser.newContext({
    viewport: viewports[viewport],
    colorScheme: effectiveTheme,
    reducedMotion: 'reduce',
    locale: effectiveLocale === 'ru' ? 'ru-RU' : 'en-US',
    timezoneId: 'UTC',
  });
  try {
    await context.addInitScript(
      ({ lang, activeTheme, mockRole }) => {
        try {
          window.localStorage.setItem('waygate.lang', lang);
          window.localStorage.setItem('waygate.theme', activeTheme);
          if (mockRole) window.localStorage.setItem('waygate.mockRole', mockRole);
          else window.localStorage.removeItem('waygate.mockRole');
        } catch {
          // Sandboxed iframes (e.g. <iframe sandbox="" srcDoc="...">) have an opaque origin.
        }
        try {
          document.documentElement.setAttribute('data-theme', activeTheme);
          document.documentElement.classList.toggle('dark', activeTheme === 'dark');
          document.documentElement.classList.toggle('light', activeTheme === 'light');
        } catch {
          // Ignore document access errors inside opaque frames.
        }
        let state = 0x57415947;
        const nextU32 = () => {
          state = (state + 0x6d2b79f5) | 0;
          let t = Math.imul(state ^ (state >>> 15), 1 | state);
          t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t;
          return (t ^ (t >>> 14)) >>> 0;
        };
        Math.random = () => nextU32() / 4294967296;
        if (typeof crypto !== 'undefined' && typeof crypto.getRandomValues === 'function') {
          crypto.getRandomValues = <T extends ArrayBufferView | null>(array: T): T => {
            if (array) {
              const bytes = new Uint8Array(array.buffer, array.byteOffset, array.byteLength);
              for (let i = 0; i < bytes.length; i += 1) {
                bytes[i] = nextU32() & 0xff;
              }
            }
            return array;
          };
        }
      },
      { lang: effectiveLocale, activeTheme: effectiveTheme, mockRole: scenario.role ?? null },
    );
    const page = await context.newPage();
    await page.clock.setFixedTime(new Date('2026-12-02T15:00:00Z'));
    const errors: string[] = [];
    page.on('pageerror', (error) => errors.push(normalise(error.message)));
    page.on('console', (message) => {
      if (message.type() === 'error') errors.push(normalise(message.text()));
    });
    page.on('response', (response) => {
      if (response.status() >= 500) errors.push(`HTTP ${response.status()} ${normalise(response.url())}`);
    });

    await page.goto(`${url}${scenario.path}`, { waitUntil: 'load', timeout: 60_000 });
    await page.locator('main').waitFor({ state: 'visible', timeout: 30_000 });
    await page.locator('main h1, main h2').first().waitFor({ state: 'visible', timeout: 30_000 });
    await waitForDocumentSettled(page);

    await page.addStyleTag({
      content:
        '*,*::before,*::after { animation: none !important; transition: none !important; caret-color: transparent !important; }',
    });

    if (scenario.steps) {
      if (stepTimeoutMs !== undefined) page.setDefaultTimeout(stepTimeoutMs);
      await scenario.steps(page);
      await waitForDocumentSettled(page, 8_000);
    }

    await page.evaluate(async () => {
      await document.fonts.ready;
    });
    await page.evaluate(async () => {
      await new Promise<void>((done) => {
        requestAnimationFrame(() => requestAnimationFrame(() => done()));
      });
    });

    const modalOpen = (await page.locator('[aria-modal="true"]:visible, dialog:modal').count()) > 0;
    const audit = await page.evaluate(auditPage, { viewportOnly: modalOpen });
    const png = await page.screenshot({ fullPage: !modalOpen, animations: 'disabled' });
    return { audit, png, errors };
  } finally {
    await context.close();
  }
}

async function startServer(cwd: string, logPath: string) {
  const port = await new Promise<number>((resolvePort, reject) => {
    const server = createServer();
    server.on('error', reject);
    server.listen(0, '127.0.0.1', () => {
      const address = server.address();
      if (!address || typeof address === 'string') {
        reject(new Error('Failed to bind ephemeral port'));
        return;
      }
      server.close(() => resolvePort(address.port));
    });
  });

  const child = spawn(
    'npm',
    ['run', 'dev', '--', '--host', '127.0.0.1', '--port', String(port), '--strictPort', '--bypass-lock'],
    {
      cwd,
      detached: true,
      env: { ...process.env, VITE_API_MOCKS: 'on' },
      stdio: ['ignore', 'pipe', 'pipe'],
    },
  );
  let log = '';
  child.stdout.on('data', (data: Buffer) => {
    log += data.toString();
  });
  child.stderr.on('data', (data: Buffer) => {
    log += data.toString();
  });
  let spawnError: Error | undefined;
  child.on('error', (error) => {
    spawnError = error;
  });

  const url = `http://127.0.0.1:${port}`;
  const stop = () => {
    writeFileSync(logPath, log);
    if (child.pid) {
      try {
        process.kill(-child.pid, 'SIGTERM');
      } catch (error) {
        if ((error as NodeJS.ErrnoException).code !== 'ESRCH') throw error;
      }
    }
  };

  try {
    const deadline = Date.now() + 90_000;
    while (Date.now() < deadline) {
      if (spawnError) throw spawnError;
      if (child.exitCode !== null) throw new Error(`Dev server exited ${child.exitCode}\n${log}`);
      try {
        const response = await fetch(url, { signal: AbortSignal.timeout(2000) });
        if (response.ok) return { url, stop };
      } catch {
        /* wait for listener */
      }
      await delay(200);
    }
    throw new Error(`Dev server timeout\n${log}`);
  } catch (error) {
    stop();
    throw error;
  }
}

function invokedDirectly(): boolean {
  const entry = process.argv[1];
  if (!entry) return false;
  try {
    return realpathSync(resolve(entry)) === realpathSync(fileURLToPath(import.meta.url));
  } catch {
    return false;
  }
}

if (invokedDirectly()) {
  const args = process.argv.slice(2);
  const dir = verifyDir();
  const reportPath = join(dir, 'report.json');
  if (args[0] === 'accept') {
    runAccept(args.slice(1), reportPath);
  } else {
    await runVerify(args, dir, reportPath);
  }
}
