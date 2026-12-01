import { useCallback, useMemo } from 'react';
import { QueryClient, QueryClientProvider, useQueryClient } from '@tanstack/react-query';
import { BrowserRouter, useNavigate } from 'react-router-dom';
import { authApi } from '../api/queries';
import { SSEProvider, useSSE } from '../api/sse';
import { AppShell } from '../components/shell';
import { ToastProvider, useToast } from '../components/ui';
import { BootScreen } from '../features/auth';
import { AuthProvider, useAuth } from './AuthContext';
import { AuthenticatedRoutes, DocumentTitleSync, UnauthenticatedRoutes } from './routes';

function createDefaultQueryClient(): QueryClient {
  return new QueryClient({
    defaultOptions: {
      queries: {
        retry: 1,
        refetchOnWindowFocus: false,
        staleTime: 10_000,
      },
    },
  });
}

const defaultQueryClient = createDefaultQueryClient();

function AuthenticatedShell() {
  const { admin, clearSession } = useAuth();
  const { state: sseState, reconnectNow } = useSSE();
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
        navigate('/login', { replace: true });
      });
  }, [clearSession, navigate, queryClient]);

  return (
    <AppShell
      admin={admin}
      sseState={sseState}
      onReconnectSSE={reconnectNow}
      onSignOut={handleSignOut}
      onToast={toast}
    >
      <AuthenticatedRoutes />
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
        <UnauthenticatedRoutes />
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
  const { toast } = useToast();
  const queryClient = useQueryClient();

  const handleSyncWarning = useCallback(
    (warning: string) => {
      toast({
        severity: 'warning',
        title: 'Node Sync Warning',
        description: warning,
      });
    },
    [toast],
  );

  const handleSessionCleared = useCallback(() => {
    queryClient.clear();
  }, [queryClient]);

  return (
    <AuthProvider
      skipInitialBoot={skipInitialBoot}
      onSyncWarning={handleSyncWarning}
      onSessionCleared={handleSessionCleared}
    >
      <AppContent />
    </AuthProvider>
  );
}

export interface AppRootProps {
  queryClient?: QueryClient;
  skipInitialBoot?: boolean;
}

export function AppRoot({ queryClient, skipInitialBoot = false }: AppRootProps = {}) {
  const activeQueryClient = useMemo(() => queryClient ?? defaultQueryClient, [queryClient]);

  return (
    <QueryClientProvider client={activeQueryClient}>
      <ToastProvider>
        <AuthWithToast skipInitialBoot={skipInitialBoot} />
      </ToastProvider>
    </QueryClientProvider>
  );
}

export function App() {
  return (
    <BrowserRouter>
      <AppRoot />
    </BrowserRouter>
  );
}

export default App;
