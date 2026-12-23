import '../src/styles/tokens.css';
import '../src/styles/global.css';

import { useEffect, useState, type ComponentType } from 'react';
import addonA11y from '@storybook/addon-a11y';
import addonDocs from '@storybook/addon-docs';
import { definePreview } from '@storybook/react-vite';
import { definePreviewAddon } from 'storybook/internal/csf';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import {
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
} from '@tanstack/react-router';
import addonMsw from 'msw-storybook-addon';
import { parseStandardSearch, stringifyStandardSearch } from '@/common/router';
import { ToastProvider } from '@/common/ui';
import { I18nProvider, registerLocaleMessages, type Lang } from '@/i18n';
import { en } from '@/i18n/locales/en';
import { ru } from '@/i18n/locales/ru';
import { auditPage, type Rule } from '../scripts/verify/audit';

registerLocaleMessages('en', en);
registerLocaleMessages('ru', ru);

export const STORY_NOW = new Date('2026-12-02T15:00:00Z');

const STORY_RULES = ['icon-off-center', 'text-clipped', 'broken-image'] as const satisfies readonly Rule[];

const isVitestBrowser = typeof globalThis !== 'undefined' && '__vitest_browser__' in globalThis;

let activeQueryClient: QueryClient | null = null;
let resetMockStateFn: (() => void) | null = null;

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

const NOOP_MSW_GUARD = {
  use() {
    throw new Error(
      'Story called msw.use(...) without declaring parameters: { useMsw: true } in meta or story.',
    );
  },
  resetHandlers() {},
};

async function waitForTwoFrames(): Promise<void> {
  await new Promise<void>((resolve) => {
    requestAnimationFrame(() => requestAnimationFrame(() => resolve()));
  });
}

async function waitForQueriesSettled(timeoutMs = 3_000): Promise<void> {
  const deadline = Date.now() + timeoutMs;
  let idleTicks = 0;
  while (Date.now() < deadline) {
    const busy =
      activeQueryClient !== null &&
      (activeQueryClient.isFetching() > 0 || activeQueryClient.isMutating() > 0);
    if (!busy) {
      idleTicks += 1;
      if (idleTicks >= 2) {
        return;
      }
    } else {
      idleTicks = 0;
    }
    await new Promise((resolve) => setTimeout(resolve, 16));
  }
}

const lazyMswAndSettleAddon = definePreviewAddon({
  async beforeEach(context) {
    const params = context.parameters as { useMsw?: boolean } | undefined;
    if (!params?.useMsw) {
      (context as { msw?: unknown }).msw = NOOP_MSW_GUARD;
      return;
    }
    if (!resetMockStateFn) {
      const mod = await import('@/app/mocks/handlers');
      resetMockStateFn = mod.resetMockState;
    }
    resetMockStateFn();
  },
  async afterEach(context) {
    const params = context.parameters as { skipQuerySettle?: boolean } | undefined;
    if (!params?.skipQuerySettle) {
      await waitForQueriesSettled();
    }
    await document.fonts.ready;
    await waitForTwoFrames();
  },
});

function EmptyChildRoute() {
  return null;
}

function StoryProviders({ Story, locale }: { Story: ComponentType; locale: Lang }) {
  const [state] = useState(() => {
    const queryClient = new QueryClient({
      defaultOptions: { queries: { retry: false, staleTime: Infinity, gcTime: 0 } },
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
    return { queryClient, router };
  });

  useEffect(() => {
    activeQueryClient = state.queryClient;
    return () => {
      if (activeQueryClient === state.queryClient) {
        activeQueryClient = null;
      }
      state.queryClient.clear();
    };
  }, [state.queryClient]);

  return (
    <I18nProvider key={locale} initialLang={locale}>
      <QueryClientProvider client={state.queryClient}>
        <ToastProvider>
          <RouterProvider router={state.router} />
        </ToastProvider>
      </QueryClientProvider>
    </I18nProvider>
  );
}

const VIEWPORT_OPTIONS = {
  mobile: { name: 'Mobile 390', styles: { width: '390px', height: '844px' }, type: 'mobile' as const },
  mobile390: { name: 'Mobile 390', styles: { width: '390px', height: '844px' }, type: 'mobile' as const },
  mobile1: { name: 'Small Mobile', styles: { width: '375px', height: '667px' }, type: 'mobile' as const },
  mobile2: { name: 'Large Mobile', styles: { width: '414px', height: '896px' }, type: 'mobile' as const },
  tablet: { name: 'Tablet', styles: { width: '1024px', height: '768px' }, type: 'tablet' as const },
};

export default definePreview({
  addons: [
    lazyMswAndSettleAddon,
    ...(isVitestBrowser ? [] : [addonDocs()]),
    addonA11y(),
    addonMsw(setupStorybookMsw),
  ],
  parameters: {
    layout: 'padded',
    a11y: {
      test: 'error',
    },
    backgrounds: { disable: true },
    viewport: {
      options: VIEWPORT_OPTIONS,
    },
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
    theme: {
      description: 'Color theme',
      toolbar: {
        title: 'Theme',
        icon: 'mirror',
        items: [
          { value: 'dark', title: 'Dark' },
          { value: 'light', title: 'Light' },
        ],
        dynamicTitle: true,
      },
    },
  },
  initialGlobals: {
    locale: 'en',
    theme: 'dark',
  },
  afterEach: async () => {
    await waitForTwoFrames();
    const { violations } = auditPage(document.body, { only: [...STORY_RULES] });
    if (violations.length > 0) {
      const details = violations.map((v) => `[${v.rule}] ${v.key} — ${v.message}`);
      throw new Error(`Story visual invariants failed (${violations.length}):\n${details.join('\n')}`);
    }
  },
  decorators: [
    (Story, { globals }) => {
      const locale: Lang = globals['locale'] === 'ru' ? 'ru' : 'en';
      const theme = globals['theme'] === 'light' ? 'light' : 'dark';
      if (typeof document !== 'undefined') {
        document.documentElement.setAttribute('data-theme', theme);
        document.documentElement.classList.toggle('dark', theme === 'dark');
        document.documentElement.classList.toggle('light', theme === 'light');
      }
      return <StoryProviders Story={Story} locale={locale} />;
    },
  ],
});
