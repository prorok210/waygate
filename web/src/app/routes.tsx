import { Suspense, lazy, useCallback, useEffect, useState } from 'react';
import type { ReactNode } from 'react';
import type { QueryClient } from '@tanstack/react-query';
import { QueryClientProvider, useQueryClient } from '@tanstack/react-query';
import { useLocation, useRouteContext } from '@tanstack/react-router';
import { useSyncedSearchParams } from '@/common/hooks/useSyncedSearchParams';
import { formatLocationHref, normalizePath } from '@/common/router';
import { RouterRedirect } from '@/common/ui/RouterRedirect';
import { ToastProvider } from '@/common/ui/ToastProvider';
import { I18nProvider, getActiveLang, loadLocaleNamespaces, useI18n } from '@/i18n';
import type { I18nKey, LocaleNamespace } from '@/i18n';
import {
  AuthProvider,
  BootScreen,
  isAuthPath,
  resolveOptionalReturnUrl,
  resolveSafeReturnUrl,
  useAuth,
  type AuthStatus,
} from '@/modules/auth';
import { SignInPage } from '@/pages/SignInPage';
import { TotpChallengePage } from '@/pages/TotpChallengePage';

export interface AppRouterContext {
  queryClient: QueryClient;
  skipInitialBoot: boolean;
  extraContent?: ReactNode;
}

function withNamespaces<T>(
  namespaces: readonly LocaleNamespace[],
  loader: () => Promise<T>,
): () => Promise<T> {
  return async () => {
    const [, mod] = await Promise.all([loadLocaleNamespaces(getActiveLang(), namespaces), loader()]);
    return mod;
  };
}

const NotFoundPage = lazy(() => import('@/pages/NotFoundPage').then((m) => ({ default: m.NotFoundPage })));
const AuthenticatedApp = lazy(
  withNamespaces(['live', 'cluster', 'alerts'], () =>
    import('./AuthenticatedApp').then((m) => ({ default: m.AuthenticatedApp })),
  ),
);
const AddNodeDrawer = lazy(
  withNamespaces(['nodes', 'providers'], () =>
    import('@/modules/node-enrollment').then((m) => ({ default: m.AddNodeDrawer })),
  ),
);
const OverviewPage = lazy(
  withNamespaces(['overview', 'alerts', 'audit'], () =>
    import('@/pages/OverviewPage').then((m) => ({ default: m.OverviewPage })),
  ),
);
const NodesPage = lazy(
  withNamespaces(['nodes', 'ip', 'mirrors', 'chains'], () =>
    import('@/pages/NodesPage').then((m) => ({ default: m.NodesPage })),
  ),
);
const NodeDetailPage = lazy(
  withNamespaces(['nodes', 'cores', 'chains', 'ip', 'mirrors', 'providers', 'transitInbounds'], () =>
    import('@/pages/NodeDetailPage').then((m) => ({ default: m.NodeDetailPage })),
  ),
);
const NodeCoreEditPage = lazy(
  withNamespaces(['nodes', 'cores', 'chains', 'transitInbounds'], () =>
    import('@/pages/NodeCoreEditPage').then((m) => ({ default: m.NodeCoreEditPage })),
  ),
);
const GatewaysPage = lazy(
  withNamespaces(['gateways'], () =>
    import('@/pages/GatewaysPage').then((m) => ({ default: m.GatewaysPage })),
  ),
);
const ProvidersPage = lazy(
  withNamespaces(['providers'], () =>
    import('@/pages/ProvidersPage').then((m) => ({ default: m.ProvidersPage })),
  ),
);
const AddProviderPage = lazy(
  withNamespaces(['providers'], () =>
    import('@/pages/AddProviderPage').then((m) => ({ default: m.AddProviderPage })),
  ),
);
const ChainsPage = lazy(
  withNamespaces(['chains', 'nodes', 'gateways'], () =>
    import('@/pages/ChainsPage').then((m) => ({ default: m.ChainsPage })),
  ),
);
const ChainDetailPage = lazy(
  withNamespaces(['chains', 'nodes', 'gateways', 'cores', 'transitInbounds'], () =>
    import('@/pages/ChainDetailPage').then((m) => ({ default: m.ChainDetailPage })),
  ),
);
const UsersPage = lazy(
  withNamespaces(['users', 'subscriptions', 'chains', 'mirrors', 'settings'], () =>
    import('@/pages/UsersPage').then((m) => ({ default: m.UsersPage })),
  ),
);
const UserDetailPage = lazy(
  withNamespaces(['users', 'subscriptions', 'chains', 'mirrors', 'settings'], () =>
    import('@/pages/UserDetailPage').then((m) => ({ default: m.UserDetailPage })),
  ),
);
const SubscriptionsPage = lazy(
  withNamespaces(['subscriptions', 'mirrors', 'settings', 'chains', 'nodes', 'providers'], () =>
    import('@/pages/SubscriptionsPage').then((m) => ({ default: m.SubscriptionsPage })),
  ),
);
const AlertsPage = lazy(
  withNamespaces(['alerts', 'nodes'], () =>
    import('@/pages/AlertsPage').then((m) => ({ default: m.AlertsPage })),
  ),
);
const AuditPage = lazy(
  withNamespaces(['audit'], () => import('@/pages/AuditPage').then((m) => ({ default: m.AuditPage }))),
);
const AccountPage = lazy(
  withNamespaces(['account'], () => import('@/pages/AccountPage').then((m) => ({ default: m.AccountPage }))),
);
const AdminsPage = lazy(
  withNamespaces(['admins', 'settings'], () =>
    import('@/pages/AdminsPage').then((m) => ({ default: m.AdminsPage })),
  ),
);
const SettingsPage = lazy(
  withNamespaces(['settings', 'mirrors', 'cores', 'nodes', 'providers'], () =>
    import('@/pages/SettingsPage').then((m) => ({ default: m.SettingsPage })),
  ),
);

function resolveDocumentTitleKey(authStatus: AuthStatus, pathname: string): I18nKey {
  if (authStatus === 'booting') return 'common.loading';
  if (authStatus === 'unreachable') return 'nav.titleUnreachable';

  const norm = normalizePath(pathname);

  if (authStatus === 'unauthenticated' || authStatus === 'totp_required') {
    if (norm === '/login/totp' || norm === '/totp') {
      return 'auth.totpTitle';
    }
    return 'auth.signIn';
  }

  if (norm === '/' || norm === '/login' || norm === '/login/totp' || norm === '/totp') {
    return 'nav.titleOverview';
  }
  if (norm === '/nodes') return 'nav.nodes';
  if (norm.startsWith('/nodes/')) return 'nav.titleNodeDetail';
  if (norm === '/gateways') return 'nav.gateways';
  if (norm === '/providers') return 'nav.providers';
  if (norm === '/providers/new') return 'nav.addProvider';
  if (norm === '/chains') return 'nav.chains';
  if (norm === '/chains/new') return 'nav.createChain';
  if (norm.startsWith('/chains/')) return 'nav.titleChainDetail';
  if (norm === '/users') return 'nav.users';
  if (norm.startsWith('/users/')) return 'nav.titleUserDetail';
  if (norm === '/subscriptions') return 'nav.subscriptions';
  if (norm === '/alerts') return 'nav.alerts';
  if (norm === '/audit') return 'nav.audit';
  if (norm === '/account') return 'nav.account';
  if (norm === '/settings/admins') return 'nav.admins';
  if (norm === '/settings') return 'nav.settings';
  return 'nav.notFoundTitle';
}

export function DocumentTitleSync({ authStatus }: { authStatus: AuthStatus }) {
  const { pathname } = useLocation();
  const { t } = useI18n();

  useEffect(() => {
    const titleKey = resolveDocumentTitleKey(authStatus, pathname);
    document.title = `${t('common.brandName')} · ${t(titleKey)}`;
  }, [authStatus, pathname, t]);

  return null;
}

export function OverviewRouteView() {
  return <OverviewPage />;
}

export function NodesInventoryRoute() {
  const [searchParams, updateParams] = useSyncedSearchParams();
  const actionNew = searchParams.get('action') === 'new';
  const [drawerMounted, setDrawerMounted] = useState(actionNew);

  if (actionNew && !drawerMounted) {
    setDrawerMounted(true);
  }

  const handleOpenChange = useCallback(
    (open: boolean) => {
      if (!open && actionNew) {
        updateParams({ action: null }, { replace: true });
      }
    },
    [actionNew, updateParams],
  );

  return (
    <>
      <NodesPage />
      {drawerMounted ? (
        <Suspense fallback={null}>
          <AddNodeDrawer open={actionNew} onOpenChange={handleOpenChange} />
        </Suspense>
      ) : null}
    </>
  );
}

export function NodeDetailRouteView() {
  return <NodeDetailPage />;
}

export function NodeCoreEditRouteView() {
  return <NodeCoreEditPage />;
}

export function CoresRedirectRoute() {
  return <RouterRedirect to="/settings?tab=core" replace />;
}

export function GatewaysRouteView() {
  return <GatewaysPage />;
}

export function ProvidersRouteView() {
  return <ProvidersPage />;
}

export function ProviderCreateRouteView() {
  return <AddProviderPage />;
}

export function ChainsInventoryRoute() {
  const { pathname } = useLocation();
  const [searchParams] = useSyncedSearchParams();
  if (normalizePath(pathname) !== '/chains') {
    return null;
  }
  if (searchParams.get('action') === 'new') {
    return <RouterRedirect to="/chains/new" replace />;
  }
  const chainParam = searchParams.get('chain');
  if (chainParam && /^\d+$/.test(chainParam)) {
    return <RouterRedirect to={`/chains/${chainParam}`} replace />;
  }
  return <ChainsPage />;
}

export function ChainCreateRouteView() {
  return <ChainDetailPage mode="create" />;
}

export function ChainEditRouteView() {
  return <ChainDetailPage mode="edit" />;
}

export function UsersRouteView() {
  return <UsersPage />;
}

export function UserDetailRouteView() {
  return <UserDetailPage />;
}

export function SubscriptionsRouteView() {
  return <SubscriptionsPage />;
}

export function AlertsRouteView() {
  return <AlertsPage />;
}

export function IPLifecycleRedirectRoute() {
  const { pathname } = useLocation();
  const [searchParams] = useSyncedSearchParams();
  if (normalizePath(pathname) !== '/ip-lifecycle') {
    return null;
  }
  const nodeIdParam = searchParams.get('node_id');

  if (nodeIdParam && /^\d+$/.test(nodeIdParam)) {
    return <RouterRedirect to={`/nodes/${nodeIdParam}?tab=ip`} replace />;
  }

  return <RouterRedirect to="/nodes" replace />;
}

export function AuditRouteView() {
  return <AuditPage />;
}

export function AccountRouteView() {
  return <AccountPage />;
}

export function AdminsRouteView() {
  return <AdminsPage />;
}

export function SettingsRouteView() {
  return <SettingsPage />;
}

export function NotFoundRouteView() {
  return <NotFoundPage />;
}

function AuthReturnRedirect() {
  const { pathname } = useLocation();
  const { returnUrl } = useAuth();
  const [searchParams] = useSyncedSearchParams();
  if (!isAuthPath(normalizePath(pathname))) {
    return null;
  }
  const queryReturnUrl = searchParams.get('returnUrl');
  const target = queryReturnUrl ? resolveSafeReturnUrl(queryReturnUrl) : resolveSafeReturnUrl(returnUrl);
  return <RouterRedirect to={target} replace />;
}

export function LoginRouteView() {
  const { status } = useAuth();
  if (status === 'authenticated') {
    return <AuthReturnRedirect />;
  }
  return <SignInPage />;
}

export function TotpRouteView() {
  const { status } = useAuth();
  if (status === 'authenticated') {
    return <AuthReturnRedirect />;
  }
  return <TotpChallengePage />;
}

export function TotpAliasRouteView() {
  return <AuthReturnRedirect />;
}

function UnauthenticatedRedirect() {
  const location = useLocation();
  const { returnUrl, suppressReturnUrlRedirect } = useAuth();
  if (suppressReturnUrlRedirect) {
    return <RouterRedirect to="/login" replace />;
  }
  const currentTarget = formatLocationHref(location);
  const target = resolveOptionalReturnUrl(currentTarget) ?? resolveOptionalReturnUrl(returnUrl);
  const loginTo = target ? `/login?returnUrl=${encodeURIComponent(target)}` : '/login';
  return <RouterRedirect to={loginTo} replace />;
}

function UnauthenticatedGate() {
  const { suppressReturnUrlRedirect, clearReturnUrlSuppression } = useAuth();
  const { pathname } = useLocation();
  const norm = normalizePath(pathname).toLowerCase();

  useEffect(() => {
    if (!suppressReturnUrlRedirect) return;
    if (norm === '/login' || norm === '/login/totp') {
      clearReturnUrlSuppression();
    }
  }, [norm, suppressReturnUrlRedirect, clearReturnUrlSuppression]);

  if (norm === '/login') {
    return <SignInPage />;
  }

  if (norm === '/login/totp') {
    return <TotpChallengePage />;
  }

  return <UnauthenticatedRedirect />;
}

function AppContent() {
  const { status, clearSession } = useAuth();
  const queryClient = useQueryClient();

  const handleUnauthorized = useCallback(() => {
    queryClient.clear();
    clearSession({ preserveReturnUrl: true });
  }, [clearSession, queryClient]);

  if (status === 'booting' || status === 'unreachable') {
    return (
      <>
        <DocumentTitleSync authStatus={status} />
        <BootScreen />
      </>
    );
  }

  if (status === 'unauthenticated' || status === 'totp_required') {
    return (
      <>
        <DocumentTitleSync authStatus={status} />
        <UnauthenticatedGate />
      </>
    );
  }

  return (
    <>
      <DocumentTitleSync authStatus={status} />
      <Suspense fallback={<BootScreen />}>
        <AuthenticatedApp onUnauthorized={handleUnauthorized} />
      </Suspense>
    </>
  );
}

function AuthWithToast({ skipInitialBoot = false }: { skipInitialBoot?: boolean }) {
  const queryClient = useQueryClient();

  const handleSessionCleared = useCallback(() => {
    queryClient.clear();
  }, [queryClient]);

  return (
    <AuthProvider skipInitialBoot={skipInitialBoot} onSessionCleared={handleSessionCleared}>
      <AppContent />
    </AuthProvider>
  );
}

export function RootShell() {
  const { queryClient, skipInitialBoot, extraContent } = useRouteContext({
    strict: false,
  }) as AppRouterContext;

  return (
    <QueryClientProvider client={queryClient}>
      <I18nProvider>
        <ToastProvider>
          <AuthWithToast skipInitialBoot={skipInitialBoot} />
          {extraContent}
        </ToastProvider>
      </I18nProvider>
    </QueryClientProvider>
  );
}
