import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { chromium, defineConfig, devices } from '@playwright/test';
import { DEFAULT_RUNTIME_FILE_PATH, resolveRuntimeFilePath } from './e2e/fixtures/paths';

function findLatestChromiumInDir(browsersDir: string): string | undefined {
  if (!fs.existsSync(browsersDir)) return undefined;

  let entries: fs.Dirent[];
  try {
    entries = fs.readdirSync(browsersDir, { withFileTypes: true });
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
      const candidate = path.join(browsersDir, dirName, ...segments);
      if (fs.existsSync(candidate)) {
        return candidate;
      }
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
      const candidate = path.join(browsersDir, dirName, ...segments);
      if (fs.existsSync(candidate)) {
        return candidate;
      }
    }
  }

  return undefined;
}

export function resolveChromiumExecutablePath(): string | undefined {
  const envPath = process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH?.trim();
  if (envPath && fs.existsSync(envPath)) {
    return envPath;
  }

  try {
    const defaultPath = chromium.executablePath();
    if (defaultPath && fs.existsSync(defaultPath)) {
      return defaultPath;
    }
  } catch {
    // Fall back to cache discovery below.
  }

  const searchDirs = [
    process.env.PLAYWRIGHT_BROWSERS_PATH?.trim(),
    path.join(os.homedir(), 'Library', 'Caches', 'ms-playwright'),
    path.join(os.homedir(), '.cache', 'ms-playwright'),
  ].filter((dir): dir is string => Boolean(dir));

  for (const dir of searchDirs) {
    const found = findLatestChromiumInDir(dir);
    if (found) {
      return found;
    }
  }

  return undefined;
}

function resolveBaseUrl(): string {
  const envUrl = process.env.WAYGATE_E2E_URL?.trim();
  if (envUrl) {
    return envUrl;
  }

  const runtimeFile = resolveRuntimeFilePath(process.env, path.dirname(DEFAULT_RUNTIME_FILE_PATH));
  if (fs.existsSync(runtimeFile)) {
    try {
      const parsed = JSON.parse(fs.readFileSync(runtimeFile, 'utf8')) as { baseURL?: unknown };
      if (typeof parsed.baseURL === 'string' && parsed.baseURL.length > 0) {
        return parsed.baseURL;
      }
    } catch {
      // Fall back to default preview URL if runtime file is mid-write.
    }
  }

  return 'http://127.0.0.1:4173';
}

const executablePath = resolveChromiumExecutablePath();

export default defineConfig({
  testDir: './e2e/specs',
  fullyParallel: false,
  workers: 1,
  retries: process.env.CI ? 1 : 0,
  timeout: 45_000,
  expect: {
    timeout: 10_000,
  },
  globalSetup: './e2e/global-setup.ts',
  globalTeardown: './e2e/global-teardown.ts',
  reporter: [
    ['./e2e/fixtures/shard-reporter.ts'],
    ['list'],
    ['html', { open: 'never', outputFolder: 'playwright-report' }],
  ],
  use: {
    baseURL: resolveBaseUrl(),
    trace: 'retain-on-failure',
    screenshot: 'only-on-failure',
    video: 'off',
    launchOptions: executablePath ? { executablePath } : {},
  },
  projects: [
    {
      name: 'chromium',
      use: {
        ...devices['Desktop Chrome'],
        viewport: { width: 1440, height: 900 },
      },
    },
  ],
});
