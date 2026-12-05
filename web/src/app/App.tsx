import { useMemo } from 'react';
import type { ReactNode } from 'react';
import type { QueryClient } from '@tanstack/react-query';
import {
  RouterProvider,
  createBrowserHistory,
  createHashHistory,
  createMemoryHistory,
  type RouterHistory,
} from '@tanstack/react-router';
import { createDefaultQueryClient } from './queryClient';
import { createAppRouter } from './router';

const defaultQueryClient = createDefaultQueryClient();

function createDefaultHistory(): RouterHistory {
  if (import.meta.env.VITE_API_MOCKS === 'on' && import.meta.env.BASE_URL !== '/') {
    return createHashHistory();
  }
  return createBrowserHistory();
}

export interface AppRootProps {
  queryClient?: QueryClient;
  skipInitialBoot?: boolean;
  history?: RouterHistory;
  initialEntries?: string[];
  children?: ReactNode;
}

export function AppRoot({
  queryClient,
  skipInitialBoot = false,
  history,
  initialEntries,
  children,
}: AppRootProps = {}) {
  const activeQueryClient = useMemo(() => queryClient ?? defaultQueryClient, [queryClient]);
  const router = useMemo(() => {
    const activeHistory =
      history ?? (initialEntries ? createMemoryHistory({ initialEntries }) : createDefaultHistory());
    return createAppRouter({
      history: activeHistory,
      queryClient: activeQueryClient,
      skipInitialBoot,
      extraContent: children,
    });
    // Router instance is created once per AppRoot mount; dynamic context is synced below via RouterProvider.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [history]);

  return (
    <RouterProvider
      router={router}
      context={{
        queryClient: activeQueryClient,
        skipInitialBoot,
        extraContent: children,
      }}
    />
  );
}

export function App() {
  return <AppRoot />;
}

export default App;
