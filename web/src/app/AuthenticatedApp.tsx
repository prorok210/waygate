import { Suspense, lazy, useCallback, useEffect } from 'react';
import { useQueryClient } from '@tanstack/react-query';
import { Outlet, useLocation, useNavigate } from '@tanstack/react-router';
import { normalizePath } from '@/common/router';
import { Skeleton, useToast } from '@/common/ui';
import { useI18n } from '@/i18n';
import { isAuthPath, useAuth } from '@/modules/auth';
import { SSEProvider, useSSE, useSyncWarningToast } from '@/modules/live';
import { AppShell } from '@/modules/shell';
import type { Schemas } from '@/api/types';

const SoftLockDialog = lazy(() => import('@/modules/auth').then((m) => ({ default: m.SoftLockDialog })));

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
  const { admin, elevatedUntil, lockStepUp, clearSession } = useAuth();
  const { state: sseState, paused: ssePaused, togglePaused, reconnectNow } = useSSE();
  const { toast } = useToast();
  const { t } = useI18n();
  const queryClient = useQueryClient();
  const navigate = useNavigate();

  useSyncWarningToast();

  const handleSignOut = useCallback(() => {
    void authSignOut(queryClient, clearSession, navigate);
  }, [clearSession, navigate, queryClient]);

  const handleLockStepUp = useCallback(async () => {
    try {
      await lockStepUp();
      toast({
        severity: 'info',
        title: t('nav.elevatedLockedToastTitle'),
        description: t('nav.elevatedLockedToastDescription'),
      });
    } catch {
      toast({
        severity: 'error',
        title: t('nav.elevatedLockErrorToastTitle'),
      });
    }
  }, [lockStepUp, t, toast]);

  return (
    <AppShell
      admin={admin}
      elevatedUntil={elevatedUntil}
      onLockStepUp={handleLockStepUp}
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

async function authSignOut(
  queryClient: ReturnType<typeof useQueryClient>,
  clearSession: () => void,
  navigate: ReturnType<typeof useNavigate>,
) {
  const { authApi } = await import('@/modules/auth');
  await authApi
    .logout()
    .catch(() => undefined)
    .finally(() => {
      queryClient.clear();
      clearSession();
      void navigate({ to: '/login', replace: true });
    });
}

export function AuthenticatedApp({ onUnauthorized }: { onUnauthorized: () => void }) {
  const { admin, isSoftLocked, passkeysEnabled, passkeysCount, unlockSession, clearSession, refreshSession } =
    useAuth();
  const { toast } = useToast();
  const { t } = useI18n();
  const queryClient = useQueryClient();
  const navigate = useNavigate();

  const handleRoleChanged = useCallback(() => {
    void refreshSession();
  }, [refreshSession]);

  const handleUnlock = useCallback(
    (nextAdmin: Schemas['AdminIdentity'], nextCsrfToken: string) => {
      const { switchedAdmin } = unlockSession(nextAdmin, nextCsrfToken);
      if (switchedAdmin) {
        queryClient.clear();
        void navigate({ to: '/', replace: true, ignoreBlocker: true });
        toast({
          severity: 'info',
          title: t('auth.softLockSwitchedTitle', { username: nextAdmin.username }),
          description: t('auth.softLockSwitchedDescription'),
        });
      }
      void refreshSession();
    },
    [navigate, queryClient, refreshSession, t, toast, unlockSession],
  );

  const handleSignOut = useCallback(() => {
    void authSignOut(queryClient, clearSession, navigate);
  }, [clearSession, navigate, queryClient]);

  return (
    <SSEProvider enabled={!isSoftLocked} onUnauthorized={onUnauthorized} onRoleChanged={handleRoleChanged}>
      <AuthenticatedShell key={admin?.id} />
      {isSoftLocked && admin ? (
        <Suspense fallback={null}>
          <SoftLockDialog
            open={isSoftLocked}
            username={admin.username}
            passkeysEnabled={passkeysEnabled && passkeysCount > 0}
            onUnlock={handleUnlock}
            onSignOut={handleSignOut}
          />
        </Suspense>
      ) : null}
    </SSEProvider>
  );
}

export default AuthenticatedApp;
