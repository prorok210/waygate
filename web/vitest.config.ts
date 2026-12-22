import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { storybookTest } from '@storybook/addon-vitest/vitest-plugin';
import tailwindcss from '@tailwindcss/vite';
import react from '@vitejs/plugin-react';
import { playwright } from '@vitest/browser-playwright';
import { defineConfig } from 'vitest/config';

const __dirname = path.dirname(fileURLToPath(import.meta.url));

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
      if (fs.existsSync(candidate)) return candidate;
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
      if (fs.existsSync(candidate)) return candidate;
    }
  }

  return undefined;
}

function resolveChromiumExecutablePath(): string | undefined {
  const envPath = process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH?.trim();
  if (envPath && fs.existsSync(envPath)) return envPath;

  const searchDirs = [
    process.env.PLAYWRIGHT_BROWSERS_PATH?.trim(),
    path.join(os.homedir(), 'Library', 'Caches', 'ms-playwright'),
    path.join(os.homedir(), '.cache', 'ms-playwright'),
  ].filter((dir): dir is string => Boolean(dir));

  for (const dir of searchDirs) {
    const found = findLatestChromiumInDir(dir);
    if (found) return found;
  }

  return undefined;
}

const DOM_TS_TESTS = [
  'src/api/__tests__/sseClient.test.ts',
  'src/common/__tests__/commonUtils.test.ts',
  'src/common/__tests__/probePreferences.test.ts',
  'src/common/__tests__/sanitizeSvg.test.ts',
  'src/common/ui/TelemetryChart/__tests__/telemetryMath.test.ts',
  'src/modules/chains/__tests__/canvasLayout.test.ts',
  'src/modules/subscriptions/__tests__/formatters.test.ts',
];

const executablePath = resolveChromiumExecutablePath();

export default defineConfig({
  cacheDir: path.resolve(__dirname, 'node_modules/.vitest'),
  plugins: [react()],
  resolve: {
    alias: {
      '@': path.resolve(__dirname, 'src'),
    },
  },
  test: {
    globals: false,
    coverage: {
      provider: 'v8',
      reporter: ['text', 'html', 'json-summary', 'lcov'],
      reportsDirectory: './coverage',
      include: ['src/**/*.{ts,tsx}'],
      exclude: [
        'src/api/schema.generated.ts',
        'src/app/mocks/**',
        'src/test/**',
        'src/**/*.test.{ts,tsx}',
        'src/**/*.stories.{ts,tsx}',
        'src/main.tsx',
      ],
    },
    projects: [
      {
        extends: true,
        test: {
          name: 'unit-node',
          environment: 'node',
          pool: 'threads',
          setupFiles: ['./src/test/setupNode.ts'],
          include: ['src/**/*.test.ts', 'e2e/**/*.test.ts'],
          exclude: ['e2e/specs/**', 'node_modules/**', 'dist/**', ...DOM_TS_TESTS],
        },
      },
      {
        extends: true,
        test: {
          name: 'unit-jsdom',
          environment: 'jsdom',
          pool: 'threads',
          testTimeout: 15_000,
          setupFiles: ['./src/test/setup.ts'],
          include: ['src/**/*.test.tsx', ...DOM_TS_TESTS],
          exclude: ['e2e/specs/**', 'node_modules/**', 'dist/**'],
        },
      },
      {
        extends: true,
        plugins: [
          tailwindcss(),
          storybookTest({
            configDir: path.resolve(__dirname, '.storybook'),
          }),
        ],
        test: {
          name: 'storybook',
          browser: {
            enabled: true,
            headless: true,
            provider: playwright({
              launchOptions: executablePath ? { executablePath } : {},
              contextOptions: { reducedMotion: 'reduce' },
            }),
            instances: [{ browser: 'chromium' }],
          },
        },
      },
    ],
  },
});
