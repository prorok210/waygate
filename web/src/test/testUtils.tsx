import type { ReactElement, ReactNode } from 'react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import {
  render,
  screen,
  waitFor,
  within,
  type RenderOptions,
  type RenderResult,
} from '@testing-library/react';
import userEvent, { type UserEvent } from '@testing-library/user-event';
import { ToastProvider } from '@/common/ui';
import { I18nProvider, type Lang } from '@/i18n';
import { TestMemoryRouter, type TestRouteDef } from './TestMemoryRouter';

export type { TestRouteDef };

export function createUser(): UserEvent {
  return userEvent.setup({ delay: null });
}

export function createTestQueryClient(): QueryClient {
  return new QueryClient({
    defaultOptions: {
      queries: {
        retry: false,
        gcTime: 0,
      },
      mutations: {
        retry: false,
      },
    },
  });
}

export interface RenderWithProvidersOptions extends Omit<RenderOptions, 'wrapper'> {
  route?: string;
  initialEntries?: string[];
  routes?: TestRouteDef[];
  queryClient?: QueryClient;
  lang?: Lang;
}

export interface RenderWithProvidersResult extends RenderResult {
  queryClient: QueryClient;
}

export function renderWithProviders(
  ui: ReactElement,
  {
    route = '/',
    initialEntries,
    routes,
    queryClient,
    lang = 'en',
    ...renderOptions
  }: RenderWithProvidersOptions = {},
): RenderWithProvidersResult {
  const client = queryClient ?? createTestQueryClient();
  const entries = initialEntries ?? [route];

  function Wrapper({ children }: { children: ReactNode }) {
    return (
      <QueryClientProvider client={client}>
        <I18nProvider initialLang={lang}>
          <ToastProvider>
            <TestMemoryRouter initialEntries={entries} routes={routes}>
              {children}
            </TestMemoryRouter>
          </ToastProvider>
        </I18nProvider>
      </QueryClientProvider>
    );
  }

  return {
    queryClient: client,
    ...render(ui, { wrapper: Wrapper, ...renderOptions }),
  };
}

export interface RenderWithRoutesOptions extends Omit<RenderWithProvidersOptions, 'routes'> {
  extra?: ReactNode;
}

export function renderWithRoutes(
  routes: TestRouteDef[],
  { extra = null, ...options }: RenderWithRoutesOptions = {},
): RenderWithProvidersResult {
  return renderWithProviders(<>{extra}</>, { ...options, routes });
}

export async function selectRadixOption(
  user: UserEvent,
  trigger: HTMLElement,
  valueOrLabel: string | RegExp,
): Promise<void> {
  await user.click(trigger);
  const listbox = await screen.findByRole('listbox');
  const option = await waitFor(() => {
    if (typeof valueOrLabel === 'string') {
      const options = Array.from(listbox.querySelectorAll<HTMLElement>('[role="option"]'));
      const byValue = options.find((el) => el.getAttribute('data-option-value') === valueOrLabel);
      if (byValue) {
        return byValue;
      }
    }
    return within(listbox).getByRole('option', { name: valueOrLabel });
  });
  await user.click(option);
}

export async function getRadixSelectOptions(
  user: UserEvent,
  trigger: HTMLElement,
): Promise<Array<{ value: string; text: string; disabled: boolean }>> {
  await user.click(trigger);
  const listbox = await screen.findByRole('listbox');
  const items = Array.from(listbox.querySelectorAll<HTMLElement>('[role="option"]')).map((el) => ({
    value: el.getAttribute('data-option-value') ?? '',
    text: (el.textContent ?? '').trim(),
    disabled: el.getAttribute('aria-disabled') === 'true' || el.hasAttribute('data-disabled'),
  }));
  await user.keyboard('{Escape}');
  return items;
}

export function mockMatchMedia(matches: boolean): () => void {
  const original = window.matchMedia;
  const listeners = new Set<() => void>();
  window.matchMedia = (query: string) =>
    ({
      matches,
      media: query,
      onchange: null,
      addEventListener: (_event: string, cb: EventListenerOrEventListenerObject) => {
        if (typeof cb === 'function') {
          listeners.add(cb as () => void);
        }
      },
      removeEventListener: (_event: string, cb: EventListenerOrEventListenerObject) => {
        if (typeof cb === 'function') {
          listeners.delete(cb as () => void);
        }
      },
      addListener: (cb: () => void) => {
        listeners.add(cb);
      },
      removeListener: (cb: () => void) => {
        listeners.delete(cb);
      },
      dispatchEvent: () => false,
    }) as MediaQueryList;

  return () => {
    listeners.clear();
    window.matchMedia = original;
  };
}
