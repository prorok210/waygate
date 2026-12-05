import '../src/styles/tokens.css';
import '../src/styles/global.css';

import addonA11y from '@storybook/addon-a11y';
import addonDocs from '@storybook/addon-docs';
import { definePreview } from '@storybook/react-vite';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import {
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
} from '@tanstack/react-router';
import addonMsw from 'msw-storybook-addon';
import { resetMockState } from '@/app/mocks/handlers';
import { parseStandardSearch, stringifyStandardSearch } from '@/common/router';
import { ToastProvider } from '@/common/ui';
import { I18nProvider, type Lang } from '@/i18n';
import { auditPage, type Rule } from '../scripts/verify/audit';

export const STORY_NOW = new Date('2026-12-02T15:00:00Z');

const STORY_RULES = ['icon-off-center', 'text-clipped', 'broken-image'] as const satisfies readonly Rule[];

async function setupStorybookMsw() {
  const { setupWorker } = await import('msw/browser');
  const worker = setupWorker();
  const workerUrl = new URL('./mockServiceWorker.js', window.location.href).pathname;
  await worker.start({
    quiet: true,
    onUnhandledFrame: 'bypass',
    serviceWorker: { url: workerUrl },
  });
  return worker;
}

function EmptyChildRoute() {
  return null;
}

export default definePreview({
  addons: [addonDocs(), addonA11y(), addonMsw(setupStorybookMsw)],
  parameters: {
    layout: 'padded',
    a11y: {
      test: 'error',
    },
    backgrounds: { disable: true },
  },
  globalTypes: {
    locale: {
      description: 'Interface language',
      toolbar: {
        title: 'Locale',
        icon: 'globe',
        items: [
          { value: 'en', title: 'English' },
          { value: 'ru', title: 'Русский' },
        ],
        dynamicTitle: true,
      },
    },
  },
  initialGlobals: {
    locale: 'en',
  },
  beforeEach: () => {
    resetMockState();
  },
  afterEach: async () => {
    await document.fonts.ready;
    await new Promise<void>((resolve) => {
      requestAnimationFrame(() => requestAnimationFrame(() => resolve()));
    });
    const { violations } = auditPage(document.body, { only: [...STORY_RULES] });
    if (violations.length > 0) {
      const details = violations.map((v) => `[${v.rule}] ${v.key} — ${v.message}`);
      throw new Error(`Story visual invariants failed (${violations.length}):\n${details.join('\n')}`);
    }
  },
  decorators: [
    (Story, { globals }) => {
      const locale: Lang = globals['locale'] === 'ru' ? 'ru' : 'en';
      const queryClient = new QueryClient({
        defaultOptions: { queries: { retry: false, staleTime: Infinity } },
      });
      const rootRoute = createRootRoute({
        component: () => <Story />,
        notFoundComponent: EmptyChildRoute,
      });
      const routeTree = rootRoute.addChildren([
        createRoute({ getParentRoute: () => rootRoute, path: '/', component: EmptyChildRoute }),
        createRoute({ getParentRoute: () => rootRoute, path: '/$', component: EmptyChildRoute }),
      ]);
      const router = createRouter({
        routeTree,
        history: createMemoryHistory({ initialEntries: ['/'] }),
        parseSearch: parseStandardSearch,
        stringifySearch: stringifyStandardSearch,
      });

      return (
        <I18nProvider key={locale} initialLang={locale}>
          <QueryClientProvider client={queryClient}>
            <ToastProvider>
              <RouterProvider router={router} />
            </ToastProvider>
          </QueryClientProvider>
        </I18nProvider>
      );
    },
  ],
});
