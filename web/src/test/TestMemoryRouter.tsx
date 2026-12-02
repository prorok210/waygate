import { createContext, useContext, useMemo } from 'react';
import type { ReactNode } from 'react';
import {
  Outlet,
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
  type AnyRoute,
} from '@tanstack/react-router';
import { parseStandardSearch, stringifyStandardSearch } from '@/common/router';

export interface TestRouteDef {
  path: string;
  element: ReactNode;
}

interface TestRouterElementsValue {
  children?: ReactNode;
  routeElements: ReactNode[];
}

const TestRouterElementsContext = createContext<TestRouterElementsValue>({
  routeElements: [],
});

function TestRootComponent() {
  const { children, routeElements } = useContext(TestRouterElementsContext);
  if (routeElements.length === 0) {
    return <>{children}</>;
  }
  return (
    <>
      {children}
      <Outlet />
    </>
  );
}

function makeIndexedRouteComponent(index: number) {
  return function IndexedTestRoute() {
    const { routeElements } = useContext(TestRouterElementsContext);
    return <>{routeElements[index] ?? null}</>;
  };
}

function EmptyFallbackRoute() {
  return null;
}

function normalizeTestRoutePath(rawPath: string): string {
  if (rawPath === '*') return '/$';
  return rawPath.replace(/:([a-zA-Z0-9_]+)/g, '$$$1');
}

export interface TestMemoryRouterProps {
  initialEntries?: string[];
  routes?: TestRouteDef[];
  children?: ReactNode;
}

export function TestMemoryRouter({ initialEntries = ['/'], routes, children }: TestMemoryRouterProps) {
  const routeElements = useMemo(() => (routes ?? []).map((r) => r.element), [routes]);
  const routePathSignature = (routes ?? []).map((r) => normalizeTestRoutePath(r.path)).join('\0');

  const router = useMemo(() => {
    const rootRoute = createRootRoute({
      component: TestRootComponent,
      notFoundComponent: EmptyFallbackRoute,
    });

    const paths = routePathSignature ? routePathSignature.split('\0') : [];
    const childRoutes: AnyRoute[] =
      paths.length > 0
        ? paths.map((normalizedPath, index) =>
            createRoute({
              getParentRoute: () => rootRoute,
              path: normalizedPath,
              component: makeIndexedRouteComponent(index),
            }),
          )
        : [
            createRoute({
              getParentRoute: () => rootRoute,
              path: '/',
              component: EmptyFallbackRoute,
            }),
            createRoute({
              getParentRoute: () => rootRoute,
              path: '/$',
              component: EmptyFallbackRoute,
            }),
          ];

    const hasCatchAll = paths.some((p) => p === '/$');
    if (paths.length > 0 && !hasCatchAll) {
      childRoutes.push(
        createRoute({
          getParentRoute: () => rootRoute,
          path: '/$',
          component: EmptyFallbackRoute,
        }),
      );
    }

    const routeTree = rootRoute.addChildren(childRoutes);
    const history = createMemoryHistory({ initialEntries });

    const created = createRouter({
      routeTree,
      history,
      parseSearch: parseStandardSearch,
      stringifySearch: stringifyStandardSearch,
    });

    // Seed initial synchronous matches so unit tests asserting immediately after render()
    // observe the matched route without waiting for Transitioner's async microtask.
    const initialLocation = created.latestLocation;
    const initialMatches = created.matchRoutes(initialLocation);
    (created as unknown as { _committed: typeof initialMatches })._committed = initialMatches;
    created.stores.setMatches(initialMatches);
    created.stores.status.set('idle');
    created.stores.resolvedLocation.set(initialLocation);

    return created;
    // Router instance is created once per mount/route-path shape; dynamic elements sync via React context.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [routePathSignature]);

  const contextValue = useMemo<TestRouterElementsValue>(
    () => ({ children, routeElements }),
    [children, routeElements],
  );

  return (
    <TestRouterElementsContext.Provider value={contextValue}>
      <RouterProvider router={router} />
    </TestRouterElementsContext.Provider>
  );
}
