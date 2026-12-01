import { Suspense, lazy, useCallback, useEffect } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { Navigate, Route, Routes, useLocation, useNavigate, useSearchParams } from 'react-router-dom';
import { Skeleton } from '@/common/ui';
import { useI18n } from '@/i18n';
import type { I18nKey } from '@/i18n';
import {
  isAuthPath,
  resolveOptionalReturnUrl,
  resolveSafeReturnUrl,
  useAuth,
  type AuthStatus,
} from '@/modules/auth';
import { CreateChainDialog, chainsQueries } from '@/modules/chains';
import { gatewaysQueries } from '@/modules/gateways';
import { AddNodeDrawer, nodesKeys, nodesQueries } from '@/modules/nodes';
import { normalizePath } from '@/modules/shell';
import { NotFoundPage } from '@/pages/NotFoundPage';
import { SignInPage } from '@/pages/SignInPage';
import { TotpChallengePage } from '@/pages/TotpChallengePage';

const OverviewPage = lazy(() => import('@/pages/OverviewPage').then((m) => ({ default: m.OverviewPage })));
const NodesPage = lazy(() => import('@/pages/NodesPage').then((m) => ({ default: m.NodesPage })));
const NodeDetailPage = lazy(() =>
  import('@/pages/NodeDetailPage').then((m) => ({ default: m.NodeDetailPage })),
);
const CoresPage = lazy(() => import('@/pages/CoresPage').then((m) => ({ default: m.CoresPage })));
const GatewaysPage = lazy(() => import('@/pages/GatewaysPage').then((m) => ({ default: m.GatewaysPage })));
const ProvidersPage = lazy(() => import('@/pages/ProvidersPage').then((m) => ({ default: m.ProvidersPage })));
const ChainsPage = lazy(() => import('@/pages/ChainsPage').then((m) => ({ default: m.ChainsPage })));
const UsersPage = lazy(() => import('@/pages/UsersPage').then((m) => ({ default: m.UsersPage })));
const UserDetailPage = lazy(() =>
  import('@/pages/UserDetailPage').then((m) => ({ default: m.UserDetailPage })),
);
const SubscriptionsPage = lazy(() =>
  import('@/pages/SubscriptionsPage').then((m) => ({ default: m.SubscriptionsPage })),
);
const AlertsPage = lazy(() => import('@/pages/AlertsPage').then((m) => ({ default: m.AlertsPage })));
const IPLifecyclePage = lazy(() =>
  import('@/pages/IPLifecyclePage').then((m) => ({ default: m.IPLifecyclePage })),
);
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
  if (norm === '/cores') return 'nav.cores';
  if (norm === '/gateways') return 'nav.gateways';
  if (norm === '/providers') return 'nav.providers';
  if (norm === '/chains') return 'nav.chains';
  if (norm === '/chains/new') return 'nav.createChain';
  if (norm === '/users') return 'nav.users';
  if (norm.startsWith('/users/')) return 'nav.titleUserDetail';
  if (norm === '/subscriptions') return 'nav.subscriptions';
  if (norm === '/alerts') return 'nav.alerts';
  if (norm === '/ip-lifecycle') return 'nav.ipLifecycle';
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

function NodesInventoryRoute() {
  const [searchParams, setSearchParams] = useSearchParams();
  const actionNew = searchParams.get('action') === 'new';

  const handleOpenChange = useCallback(
    (open: boolean) => {
      if (!open && actionNew) {
        const next = new URLSearchParams(searchParams);
        next.delete('action');
        setSearchParams(next, { replace: true });
      }
    },
    [actionNew, searchParams, setSearchParams],
  );

  return (
    <>
      <NodesPage />
      <AddNodeDrawer open={actionNew} onOpenChange={handleOpenChange} />
    </>
  );
}

function ChainsRoute() {
  const location = useLocation();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const [searchParams, setSearchParams] = useSearchParams();

  const isNewRoute = normalizePath(location.pathname) === '/chains/new';
  const actionNew = searchParams.get('action') === 'new';
  const createRequested = isNewRoute || actionNew;

  const nodesQuery = useQuery({
    ...nodesQueries.list(),
    enabled: createRequested,
  });

  const gatewaysQuery = useQuery({
    ...gatewaysQueries.list(),
    enabled: createRequested,
  });

  const chainsQuery = useQuery({
    ...chainsQueries.list(),
    enabled: createRequested,
  });

  const modalOpen =
    createRequested && !nodesQuery.isLoading && !gatewaysQuery.isLoading && !chainsQuery.isLoading;

  const handleOpenChange = useCallback(
    (open: boolean) => {
      if (open) return;
      if (isNewRoute) {
        navigate('/chains', { replace: true });
        return;
      }
      if (actionNew) {
        const next = new URLSearchParams(searchParams);
        next.delete('action');
        setSearchParams(next, { replace: true });
      }
    },
    [isNewRoute, actionNew, navigate, searchParams, setSearchParams],
  );

  const handleSuccess = useCallback(
    (saved: { id: number }) => {
      navigate(`/chains?chain=${saved.id}`, { replace: true });
    },
    [navigate],
  );

  const handleClusterMutated = useCallback(() => {
    void queryClient.invalidateQueries({ queryKey: nodesKeys.all() });
  }, [queryClient]);

  return (
    <>
      <ChainsPage />
      <CreateChainDialog
        open={modalOpen}
        onOpenChange={handleOpenChange}
        nodes={nodesQuery.data?.items ?? []}
        gateways={gatewaysQuery.data?.items ?? []}
        existingChains={chainsQuery.data?.items ?? []}
        onSuccess={handleSuccess}
        onClusterMutated={handleClusterMutated}
      />
    </>
  );
}

function AuthReturnRedirect() {
  const { returnUrl } = useAuth();
  const [searchParams] = useSearchParams();
  const queryReturnUrl = searchParams.get('returnUrl');
  const target = queryReturnUrl ? resolveSafeReturnUrl(queryReturnUrl) : resolveSafeReturnUrl(returnUrl);
  return <Navigate to={target} replace />;
}

function UnauthenticatedRedirect() {
  const location = useLocation();
  const { returnUrl, suppressReturnUrlRedirect } = useAuth();
  if (suppressReturnUrlRedirect) {
    return <Navigate to="/login" replace />;
  }
  const currentTarget = `${location.pathname}${location.search}${location.hash}`;
  const target = resolveOptionalReturnUrl(currentTarget) ?? resolveOptionalReturnUrl(returnUrl);
  const loginTo = target ? `/login?returnUrl=${encodeURIComponent(target)}` : '/login';
  return <Navigate to={loginTo} replace />;
}

export function UnauthenticatedRoutes() {
  const { suppressReturnUrlRedirect, clearReturnUrlSuppression } = useAuth();
  const { pathname } = useLocation();

  useEffect(() => {
    if (!suppressReturnUrlRedirect) return;
    const norm = normalizePath(pathname).toLowerCase();
    if (norm === '/login' || norm === '/login/totp') {
      clearReturnUrlSuppression();
    }
  }, [pathname, suppressReturnUrlRedirect, clearReturnUrlSuppression]);

  return (
    <Routes>
      <Route path="/login" element={<SignInPage />} />
      <Route path="/login/totp" element={<TotpChallengePage />} />
      <Route path="*" element={<UnauthenticatedRedirect />} />
    </Routes>
  );
}

export function AuthenticatedRoutes() {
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
      <Routes>
        <Route path="/" element={<OverviewPage />} />
        <Route path="/nodes" element={<NodesInventoryRoute />} />
        <Route path="/nodes/:id" element={<NodeDetailPage />} />
        <Route path="/cores" element={<CoresPage />} />
        <Route path="/gateways" element={<GatewaysPage />} />
        <Route path="/providers" element={<ProvidersPage />} />
        <Route path="/chains" element={<ChainsRoute />} />
        <Route path="/chains/new" element={<ChainsRoute />} />
        <Route path="/users" element={<UsersPage />} />
        <Route path="/users/:id" element={<UserDetailPage />} />
        <Route path="/subscriptions" element={<SubscriptionsPage />} />
        <Route path="/alerts" element={<AlertsPage />} />
        <Route path="/ip-lifecycle" element={<IPLifecyclePage />} />
        <Route path="/audit" element={<AuditPage />} />
        <Route path="/account" element={<AccountPage />} />
        <Route path="/settings/admins" element={<AdminsPage />} />
        <Route path="/settings" element={<SettingsPage />} />
        <Route path="/login" element={<AuthReturnRedirect />} />
        <Route path="/login/totp" element={<AuthReturnRedirect />} />
        <Route path="/totp" element={<AuthReturnRedirect />} />
        <Route path="*" element={<NotFoundPage />} />
      </Routes>
    </Suspense>
  );
}
