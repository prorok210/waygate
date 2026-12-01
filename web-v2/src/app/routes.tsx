import { Suspense, lazy, useCallback, useEffect } from 'react';
import { useQuery } from '@tanstack/react-query';
import { Link, Navigate, Route, Routes, useLocation, useNavigate, useSearchParams } from 'react-router-dom';
import { chainsApi, gatewaysApi, nodesApi, queryKeys } from '../api/queries';
import { normalizePath } from '../components/shell';
import { Skeleton, StatusBadge, SubHeaderStrip } from '../components/ui';
import { SignInPage, TotpChallengePage } from '../features/auth';
import { useAuth } from './AuthContext';
import type { AuthStatus } from './AuthContext';
import { isAuthPath, resolveOptionalReturnUrl, resolveSafeReturnUrl } from './returnUrl';

const ClusterOverviewPage = lazy(() =>
  import('../features/overview').then((m) => ({ default: m.ClusterOverviewPage })),
);
const NodesInventoryPage = lazy(() =>
  import('../features/nodes').then((m) => ({ default: m.NodesInventoryPage })),
);
const AddNodeDrawer = lazy(() => import('../features/nodes').then((m) => ({ default: m.AddNodeDrawer })));
const NodeDetailPage = lazy(() => import('../features/nodes').then((m) => ({ default: m.NodeDetailPage })));
const GatewaysPage = lazy(() => import('../features/gateways').then((m) => ({ default: m.GatewaysPage })));
const ProvidersPage = lazy(() => import('../features/providers').then((m) => ({ default: m.ProvidersPage })));
const ChainsPage = lazy(() => import('../features/chains').then((m) => ({ default: m.ChainsPage })));
const CreateChainModal = lazy(() =>
  import('../features/chains').then((m) => ({ default: m.CreateChainModal })),
);
const UsersPage = lazy(() => import('../features/users').then((m) => ({ default: m.UsersPage })));
const UserDetailPage = lazy(() => import('../features/users').then((m) => ({ default: m.UserDetailPage })));
const SubscriptionsPage = lazy(() =>
  import('../features/subscriptions').then((m) => ({ default: m.SubscriptionsPage })),
);
const AlertsPage = lazy(() => import('../features/alerts').then((m) => ({ default: m.AlertsPage })));
const IPLifecyclePage = lazy(() => import('../features/ip').then((m) => ({ default: m.IPLifecyclePage })));
const AuditPage = lazy(() => import('../features/audit').then((m) => ({ default: m.AuditPage })));
const AccountPage = lazy(() => import('../features/account').then((m) => ({ default: m.AccountPage })));
const AdminsPage = lazy(() => import('../features/admins').then((m) => ({ default: m.AdminsPage })));
const SettingsPage = lazy(() => import('../features/settings').then((m) => ({ default: m.SettingsPage })));

function RouteSkeleton() {
  return (
    <div aria-busy="true" aria-label="Loading view" className="flex flex-col gap-6 py-2">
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

function resolveDocumentTitle(authStatus: AuthStatus, pathname: string): string {
  if (authStatus === 'booting') return 'waygate · Loading…';
  if (authStatus === 'unreachable') return 'waygate · Control Plane Unreachable';

  const norm = normalizePath(pathname);

  if (authStatus === 'unauthenticated' || authStatus === 'totp_required') {
    if (norm === '/login/totp' || norm === '/totp') {
      return 'waygate · Two-Factor Verification';
    }
    return 'waygate · Sign In';
  }

  if (norm === '/' || norm === '/login' || norm === '/login/totp' || norm === '/totp') {
    return 'waygate · Cluster Overview';
  }
  if (norm === '/nodes') return 'waygate · Nodes';
  if (norm.startsWith('/nodes/')) return 'waygate · Node Detail';
  if (norm === '/gateways') return 'waygate · Gateways';
  if (norm === '/providers') return 'waygate · Providers';
  if (norm === '/chains') return 'waygate · Chains';
  if (norm === '/chains/new') return 'waygate · Create Chain';
  if (norm === '/users') return 'waygate · Users & Subscriptions';
  if (norm.startsWith('/users/')) return 'waygate · User Detail';
  if (norm === '/subscriptions') return 'waygate · Subscriptions';
  if (norm === '/alerts') return 'waygate · Alerts';
  if (norm === '/ip-lifecycle') return 'waygate · IP Lifecycle';
  if (norm === '/audit') return 'waygate · Audit Log';
  if (norm === '/account') return 'waygate · Account Security';
  if (norm === '/settings/admins') return 'waygate · Admin Accounts';
  if (norm === '/settings') return 'waygate · System Settings';
  return 'waygate · Page Not Found';
}

export function DocumentTitleSync({ authStatus }: { authStatus: AuthStatus }) {
  const { pathname } = useLocation();

  useEffect(() => {
    document.title = resolveDocumentTitle(authStatus, pathname);
  }, [authStatus, pathname]);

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
      <NodesInventoryPage />
      <AddNodeDrawer open={actionNew} onOpenChange={handleOpenChange} />
    </>
  );
}

function ChainsRoute() {
  const location = useLocation();
  const navigate = useNavigate();
  const [searchParams, setSearchParams] = useSearchParams();

  const isNewRoute = normalizePath(location.pathname) === '/chains/new';
  const actionNew = searchParams.get('action') === 'new';
  const createRequested = isNewRoute || actionNew;

  const nodesQuery = useQuery({
    queryKey: queryKeys.nodes.all(),
    queryFn: () => nodesApi.list(),
    enabled: createRequested,
  });

  const gatewaysQuery = useQuery({
    queryKey: queryKeys.gateways.all(),
    queryFn: () => gatewaysApi.list(),
    enabled: createRequested,
  });

  const chainsQuery = useQuery({
    queryKey: queryKeys.chains.all(),
    queryFn: () => chainsApi.list(),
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

  return (
    <>
      <ChainsPage />
      <CreateChainModal
        open={modalOpen}
        onOpenChange={handleOpenChange}
        nodes={nodesQuery.data?.items ?? []}
        gateways={gatewaysQuery.data?.items ?? []}
        existingChains={chainsQuery.data?.items ?? []}
        onSuccess={handleSuccess}
      />
    </>
  );
}

function NotFoundPage() {
  const { pathname } = useLocation();
  return (
    <div className="flex flex-col gap-6">
      <SubHeaderStrip
        breadcrumbs={[{ label: 'Overview', to: '/' }, { label: 'Not Found' }]}
        title="Page Not Found"
        freshness="HTTP 404"
      />
      <section
        aria-labelledby="not-found-title"
        className="waygate-card flex max-w-[560px] flex-col gap-4 rounded-[20px] border border-white/10 bg-[#111118] p-6 sm:p-8"
      >
        <div className="flex items-center gap-2.5">
          <StatusBadge variant="unknown" label="404 · Unknown Route" />
        </div>
        <h2 id="not-found-title" className="type-display text-[#F8FAFC]">
          Route not found
        </h2>
        <p className="type-body text-[#A0A4B8]">
          No console screen is registered at{' '}
          <code translate="no" className="mono text-[#F8FAFC]">
            {pathname}
          </code>
          . Return to Cluster Overview or use <kbd className="type-mono-sm">⌘K</kbd> to jump to a valid
          section.
        </p>
        <div>
          <Link
            to="/"
            className="waygate-cta-primary inline-flex h-10 items-center rounded-full px-4 text-[0.8125rem] font-semibold"
          >
            Back to Overview
          </Link>
        </div>
      </section>
    </div>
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
        <Route path="/" element={<ClusterOverviewPage />} />
        <Route path="/nodes" element={<NodesInventoryRoute />} />
        <Route path="/nodes/:id" element={<NodeDetailPage />} />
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
