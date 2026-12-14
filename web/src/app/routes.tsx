import { Suspense, lazy, useCallback, useEffect } from 'react';
import type { ReactNode } from 'react';
import type { QueryClient } from '@tanstack/react-query';
import { QueryClientProvider, useQueryClient } from '@tanstack/react-query';
import { Outlet, useLocation, useNavigate, useRouteContext } from '@tanstack/react-router';
import { useSyncedSearchParams } from '@/common/hooks/useSyncedSearchParams';
import { formatLocationHref } from '@/common/router';
import { RouterRedirect, Skeleton, ToastProvider, useToast } from '@/common/ui';
import { I18nProvider, useI18n } from '@/i18n';
import type { I18nKey } from '@/i18n';
import {
  AuthProvider,
  BootScreen,
  authApi,
  isAuthPath,
  resolveOptionalReturnUrl,
  resolveSafeReturnUrl,
  useAuth,
  type AuthStatus,
} from '@/modules/auth';
import { SSEProvider, useSSE, useSyncWarningToast } from '@/modules/live';
import { AddNodeDrawer } from '@/modules/nodes';
import { AppShell, normalizePath } from '@/modules/shell';
import { NotFoundPage } from '@/pages/NotFoundPage';
import { SignInPage } from '@/pages/SignInPage';
import { TotpChallengePage } from '@/pages/TotpChallengePage';

export interface AppRouterContext {
  queryClient: QueryClient;
  skipInitialBoot: boolean;
  extraContent?: ReactNode;
}

const OverviewPage = lazy(() => import('@/pages/OverviewPage').then((m) => ({ default: m.OverviewPage })));
const NodesPage = lazy(() => import('@/pages/NodesPage').then((m) => ({ default: m.NodesPage })));
const NodeDetailPage = lazy(() =>
  import('@/pages/NodeDetailPage').then((m) => ({ default: m.NodeDetailPage })),
);
const NodeCoreEditPage = lazy(() =>
  import('@/pages/NodeCoreEditPage').then((m) => ({ default: m.NodeCoreEditPage })),
);
const GatewaysPage = lazy(() => import('@/pages/GatewaysPage').then((m) => ({ default: m.GatewaysPage })));
const ProvidersPage = lazy(() => import('@/pages/ProvidersPage').then((m) => ({ default: m.ProvidersPage })));
const AddProviderPage = lazy(() =>
  import('@/pages/AddProviderPage').then((m) => ({ default: m.AddProviderPage })),
);
const ChainsPage = lazy(() => import('@/pages/ChainsPage').then((m) => ({ default: m.ChainsPage })));
const ChainDetailPage = lazy(() =>
  import('@/pages/ChainDetailPage').then((m) => ({ default: m.ChainDetailPage })),
);
const UsersPage = lazy(() => import('@/pages/UsersPage').then((m) => ({ default: m.UsersPage })));
const UserDetailPage = lazy(() =>
  import('@/pages/UserDetailPage').then((m) => ({ default: m.UserDetailPage })),
);
const SubscriptionsPage = lazy(() =>
  import('@/pages/SubscriptionsPage').then((m) => ({ default: m.SubscriptionsPage })),
);
const AlertsPage = lazy(() => import('@/pages/AlertsPage').then((m) => ({ default: m.AlertsPage })));
const AuditPage = lazy(() => import('@/pages/AuditPage').then((m) => ({ default: m.AuditPage })));
const AccountPage = lazy(() => import('@/pages/AccountPage').then((m) => ({ default: m.AccountPage })));
const AdminsPage = lazy(() => import('@/pages/AdminsPage').then((m) => ({ default: m.AdminsPage })));
const SettingsPage = lazy(() => import('@/pages/SettingsPage').then((m) => ({ default: m.SettingsPage })));

function RouteSkeleton() {
  const { t } = useI18n();
  return (
    <div aria-busy="true" aria-label={t('nav.loadingView')} className="flex flex-col gap-6 py-2">
      <div className="flex flex-col gap-2">
        <Skeleton variant="text" className="w-40" />
        <Skeleton variant="text" className="h-7 w-64" />
      </div>
      <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-4">
        <Skeleton variant="card" />
        <Skeleton variant="card" />
        <Skeleton variant="card" />
        <Skeleton variant="card" />
      </div>
      <Skeleton variant="chart" />
    </div>
  );
}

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
    return 'overview.title';
  }
  if (norm === '/nodes') return 'nav.nodes';
  if (norm.startsWith('/nodes/')) return 'nav.titleNodeDetail';
  if (norm === '/gateways') return 'nav.gateways';
  if (norm === '/providers') return 'nav.providers';
  if (norm === '/providers/new') return 'nav.addProvider';
  if (norm === '/chains') return 'nav.chains';
  if (norm === '/chains/new') return 'nav.createChain';
  if (norm.startsWith('/chains/')) return 'chains.titleDetail';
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
      <AddNodeDrawer open={actionNew} onOpenChange={handleOpenChange} />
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
  const rotationParam = searchParams.get('rotation');

  if (nodeIdParam && /^\d+$/.test(nodeIdParam)) {
    const nextParams = new URLSearchParams({ tab: 'ip' });
    if (rotationParam && /^\d+$/.test(rotationParam)) {
      nextParams.set('rotation', rotationParam);
    }
    return <RouterRedirect to={`/nodes/${nodeIdParam}?${nextParams.toString()}`} replace />;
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

function AuthenticatedOutlet() {
  const { returnUrl, clearReturnUrl } = useAuth();
  const { pathname } = useLocation();

  useEffect(() => {
    if (!returnUrl) return;
    const norm = normalizePath(pathname);
    if (!isAuthPath(norm)) {
      clearReturnUrl();
    }
  }, [pathname, returnUrl, clearReturnUrl]);

  return (
    <Suspense fallback={<RouteSkeleton />}>
      <Outlet />
    </Suspense>
  );
}

function AuthenticatedShell() {
  const { admin, clearSession } = useAuth();
  const { state: sseState, paused: ssePaused, togglePaused, reconnectNow } = useSSE();
  const { toast } = useToast();
  const queryClient = useQueryClient();
  const navigate = useNavigate();

  const handleSignOut = useCallback(() => {
    void authApi
      .logout()
      .catch(() => undefined)
      .finally(() => {
        queryClient.clear();
        clearSession();
        void navigate({ to: '/login', replace: true });
      });
  }, [clearSession, navigate, queryClient]);

  return (
    <AppShell
      admin={admin}
      sseState={sseState}
      ssePaused={ssePaused}
      onTogglePauseSSE={togglePaused}
      onReconnectSSE={reconnectNow}
      onSignOut={handleSignOut}
      onToast={toast}
    >
      <AuthenticatedOutlet />
    </AppShell>
  );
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
      <SSEProvider enabled onUnauthorized={handleUnauthorized}>
        <AuthenticatedShell />
      </SSEProvider>
    </>
  );
}

function AuthWithToast({ skipInitialBoot = false }: { skipInitialBoot?: boolean }) {
  const queryClient = useQueryClient();
  useSyncWarningToast();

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
