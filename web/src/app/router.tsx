import type { ReactNode } from 'react';
import type { QueryClient } from '@tanstack/react-query';
import {
  createBrowserHistory,
  createRootRouteWithContext,
  createRoute,
  createRouter,
  type RouterHistory,
} from '@tanstack/react-router';
import { parseStandardSearch, stringifyStandardSearch } from '@/common/router';
import { createDefaultQueryClient } from './queryClient';
import {
  AccountRouteView,
  AdminsRouteView,
  AlertsRouteView,
  AuditRouteView,
  ChainCreateRouteView,
  ChainEditRouteView,
  ChainsInventoryRoute,
  CoresRedirectRoute,
  GatewaysRouteView,
  IPLifecycleRedirectRoute,
  LoginRouteView,
  MirrorsRedirectRoute,
  NodeCoreEditRouteView,
  NodeDetailRouteView,
  NodesInventoryRoute,
  NotFoundRouteView,
  OverviewRouteView,
  ProvidersRedirectRoute,
  RootShell,
  SettingsRouteView,
  SubscriptionsRouteView,
  TotpAliasRouteView,
  TotpRouteView,
  UserDetailRouteView,
  UsersRouteView,
  type AppRouterContext,
} from './routes';

const rootRoute = createRootRouteWithContext<AppRouterContext>()({
  component: RootShell,
  notFoundComponent: NotFoundRouteView,
});

const overviewRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/',
  component: OverviewRouteView,
});

const nodesRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/nodes',
  component: NodesInventoryRoute,
});

const nodeDetailRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/nodes/$id',
  component: NodeDetailRouteView,
});

const nodeCoreEditRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/nodes/$id/core/edit',
  component: NodeCoreEditRouteView,
});

const coresRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/cores',
  component: CoresRedirectRoute,
});

const gatewaysRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/gateways',
  component: GatewaysRouteView,
});

const providersRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/providers',
  component: ProvidersRedirectRoute,
});

const providersSplatRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/providers/$',
  component: ProvidersRedirectRoute,
});

const chainsRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/chains',
  component: ChainsInventoryRoute,
});

const chainCreateRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/chains/new',
  component: ChainCreateRouteView,
});

const chainDetailRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/chains/$id',
  component: ChainEditRouteView,
});

const usersRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/users',
  component: UsersRouteView,
});

const userDetailRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/users/$id',
  component: UserDetailRouteView,
});

const subscriptionsRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/subscriptions',
  component: SubscriptionsRouteView,
});

const mirrorsRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/mirrors',
  component: MirrorsRedirectRoute,
});

const alertsRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/alerts',
  component: AlertsRouteView,
});

const ipLifecycleRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/ip-lifecycle',
  component: IPLifecycleRedirectRoute,
});

const auditRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/audit',
  component: AuditRouteView,
});

const accountRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/account',
  component: AccountRouteView,
});

const adminsRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/settings/admins',
  component: AdminsRouteView,
});

const legacyAdminsRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/admins',
  component: AdminsRouteView,
});

const settingsRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/settings',
  component: SettingsRouteView,
});

const loginRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/login',
  component: LoginRouteView,
});

const totpRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/login/totp',
  component: TotpRouteView,
});

const totpAliasRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/totp',
  component: TotpAliasRouteView,
});

const notFoundRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/$',
  component: NotFoundRouteView,
});

const routeTree = rootRoute.addChildren([
  overviewRoute,
  nodesRoute,
  nodeDetailRoute,
  nodeCoreEditRoute,
  coresRoute,
  gatewaysRoute,
  providersRoute,
  providersSplatRoute,
  chainsRoute,
  chainCreateRoute,
  chainDetailRoute,
  usersRoute,
  userDetailRoute,
  subscriptionsRoute,
  mirrorsRoute,
  alertsRoute,
  ipLifecycleRoute,
  auditRoute,
  accountRoute,
  adminsRoute,
  legacyAdminsRoute,
  settingsRoute,
  loginRoute,
  totpRoute,
  totpAliasRoute,
  notFoundRoute,
]);

export interface CreateAppRouterOptions {
  history?: RouterHistory;
  queryClient?: QueryClient;
  skipInitialBoot?: boolean;
  extraContent?: ReactNode;
}

export function createAppRouter(options: CreateAppRouterOptions = {}) {
  const {
    history = createBrowserHistory(),
    queryClient = createDefaultQueryClient(),
    skipInitialBoot = false,
    extraContent,
  } = options;

  return createRouter({
    routeTree,
    history,
    parseSearch: parseStandardSearch,
    stringifySearch: stringifyStandardSearch,
    context: {
      queryClient,
      skipInitialBoot,
      extraContent,
    },
  });
}

export type AppRouter = ReturnType<typeof createAppRouter>;
