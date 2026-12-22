import {
  Suspense,
  createContext,
  lazy,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useRef,
  useState,
} from 'react';
import type { ReactNode } from 'react';
import { ApiError, clearCsrfToken, configureApiClient, setCsrfToken } from '@/api/client';
import type { Schemas } from '@/api/types';
import { isSubpathMockMode } from '@/common/router';
import { authApi } from '../api/auth.queries';
import { isOperatorRole, isOwnerRole, isViewerRole } from '../model/rbac';
import { isAuthPath } from '../model/returnUrl';

const StepUpDialog = lazy(() => import('../ui/StepUpDialog').then((m) => ({ default: m.StepUpDialog })));

export type AuthStatus = 'booting' | 'unreachable' | 'unauthenticated' | 'totp_required' | 'authenticated';

export interface TotpChallengeState {
  challengeToken: string;
  username: string;
}

export interface AuthContextValue {
  status: AuthStatus;
  admin: Schemas['AdminIdentity'] | null;
  role: Schemas['AdminRole'] | null;
  isOwner: boolean;
  isOperator: boolean;
  isViewer: boolean;
  canMutate: boolean;
  csrfToken: string | null;
  totpChallenge: TotpChallengeState | null;
  health: Schemas['HealthResponse'] | null;
  bootError: string | null;
  returnUrl: string | null;
  suppressReturnUrlRedirect: boolean;
  retryBoot: () => Promise<void>;
  refreshSession: () => Promise<void>;
  setSession: (admin: Schemas['AdminIdentity'], csrfToken: string) => void;
  setTotpChallenge: (challenge: TotpChallengeState | null) => void;
  clearSession: (options?: { preserveReturnUrl?: boolean }) => void;
  clearReturnUrl: () => void;
  clearReturnUrlSuppression: () => void;
  syncCsrf: (token: string) => void;
}

const AuthContext = createContext<AuthContextValue | null>(null);

function captureReturnUrl(): string | null {
  if (typeof window === 'undefined') return null;
  if (isSubpathMockMode()) {
    const rawHash = window.location.hash.startsWith('#') ? window.location.hash.slice(1) : '';
    if (rawHash === '' || rawHash === '/') {
      return null;
    }
    const normalized = rawHash.startsWith('/') ? rawHash : `/${rawHash}`;
    const hashPath = normalized.split(/[?#]/)[0] || '/';
    if (isAuthPath(hashPath)) {
      return null;
    }
    return normalized;
  }
  const { pathname, search, hash } = window.location;
  if (isAuthPath(pathname)) {
    return null;
  }
  if (pathname === '/' && search === '' && hash === '') {
    return null;
  }
  return `${pathname}${search}${hash}`;
}

export interface AuthProviderProps {
  children: ReactNode;
  skipInitialBoot?: boolean;
  initialAdmin?: Schemas['AdminIdentity'] | null;
  onSyncWarning?: (warning: string) => void;
  onSessionCleared?: () => void;
}

export function AuthProvider({
  children,
  skipInitialBoot = false,
  initialAdmin = null,
  onSyncWarning,
  onSessionCleared,
}: AuthProviderProps) {
  const initialStatus: AuthStatus = initialAdmin
    ? 'authenticated'
    : skipInitialBoot
      ? 'unauthenticated'
      : 'booting';
  const [status, setStatus] = useState<AuthStatus>(initialStatus);
  const [admin, setAdmin] = useState<Schemas['AdminIdentity'] | null>(initialAdmin);
  const [csrfToken, setCsrfTokenState] = useState<string | null>(null);
  const [totpChallenge, setTotpChallengeState] = useState<TotpChallengeState | null>(null);
  const [health, setHealth] = useState<Schemas['HealthResponse'] | null>(null);
  const [bootError, setBootError] = useState<string | null>(null);
  const [returnUrl, setReturnUrl] = useState<string | null>(null);
  const [suppressReturnUrlRedirect, setSuppressReturnUrlRedirect] = useState(false);
  const [stepUpOpen, setStepUpOpen] = useState(false);

  const statusRef = useRef<AuthStatus>(initialStatus);
  const suppressReturnUrlRef = useRef(false);
  const stepUpPromiseRef = useRef<Promise<boolean> | null>(null);
  const stepUpResolveRef = useRef<((verified: boolean) => void) | null>(null);

  const settleStepUp = useCallback((verified: boolean) => {
    const resolve = stepUpResolveRef.current;
    stepUpResolveRef.current = null;
    stepUpPromiseRef.current = null;
    setStepUpOpen(false);
    resolve?.(verified);
  }, []);

  const requestStepUp = useCallback((): Promise<boolean> => {
    if (stepUpPromiseRef.current) {
      return stepUpPromiseRef.current;
    }
    const pending = new Promise<boolean>((resolve) => {
      stepUpResolveRef.current = resolve;
    });
    stepUpPromiseRef.current = pending;
    setStepUpOpen(true);
    return pending;
  }, []);

  const syncCsrf = useCallback((token: string) => {
    setCsrfToken(token);
    setCsrfTokenState(token);
  }, []);

  const setSession = useCallback((nextAdmin: Schemas['AdminIdentity'], nextCsrfToken: string) => {
    setCsrfToken(nextCsrfToken);
    setCsrfTokenState(nextCsrfToken);
    setAdmin(nextAdmin);
    setTotpChallengeState(null);
    setBootError(null);
    suppressReturnUrlRef.current = false;
    setSuppressReturnUrlRedirect(false);
    statusRef.current = 'authenticated';
    setStatus('authenticated');
  }, []);

  const setTotpChallenge = useCallback((challenge: TotpChallengeState | null) => {
    setTotpChallengeState(challenge);
    suppressReturnUrlRef.current = false;
    setSuppressReturnUrlRedirect(false);
    const nextStatus: AuthStatus = challenge ? 'totp_required' : 'unauthenticated';
    statusRef.current = nextStatus;
    setStatus(nextStatus);
  }, []);

  const clearSession = useCallback(
    (options?: { preserveReturnUrl?: boolean }) => {
      settleStepUp(false);
      clearCsrfToken();
      setCsrfTokenState(null);
      setAdmin(null);
      setTotpChallengeState(null);
      if (options?.preserveReturnUrl) {
        if (!(statusRef.current === 'unauthenticated' && suppressReturnUrlRef.current)) {
          suppressReturnUrlRef.current = false;
          setSuppressReturnUrlRedirect(false);
          const captured = captureReturnUrl();
          if (captured) {
            setReturnUrl(captured);
          }
        }
      } else {
        suppressReturnUrlRef.current = true;
        setSuppressReturnUrlRedirect(true);
        setReturnUrl(null);
      }
      statusRef.current = 'unauthenticated';
      setStatus('unauthenticated');
      onSessionCleared?.();
    },
    [onSessionCleared, settleStepUp],
  );

  const clearReturnUrl = useCallback(() => {
    setReturnUrl(null);
  }, []);

  const clearReturnUrlSuppression = useCallback(() => {
    suppressReturnUrlRef.current = false;
    setSuppressReturnUrlRedirect(false);
  }, []);

  const executeBootProbe = useCallback(async () => {
    try {
      const nextHealth = await authApi.health();
      setHealth(nextHealth);
    } catch (err) {
      const msg = err instanceof Error ? err.message : 'Control plane unreachable';
      setBootError(msg);
      statusRef.current = 'unreachable';
      setStatus('unreachable');
      return;
    }

    try {
      const me = await authApi.me();
      syncCsrf(me.csrf_token);
      setAdmin(me.admin);
      setTotpChallengeState(null);
      suppressReturnUrlRef.current = false;
      setSuppressReturnUrlRedirect(false);
      statusRef.current = 'authenticated';
      setStatus('authenticated');
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) {
        clearCsrfToken();
        setCsrfTokenState(null);
        setAdmin(null);
        suppressReturnUrlRef.current = false;
        setSuppressReturnUrlRedirect(false);
        const captured = captureReturnUrl();
        if (captured) {
          setReturnUrl(captured);
        }
        statusRef.current = 'unauthenticated';
        setStatus('unauthenticated');
        return;
      }
      const msg = err instanceof Error ? err.message : 'Control plane unreachable';
      setBootError(msg);
      statusRef.current = 'unreachable';
      setStatus('unreachable');
    }
  }, [syncCsrf]);

  const retryBoot = useCallback(async () => {
    statusRef.current = 'booting';
    setStatus('booting');
    setBootError(null);
    await executeBootProbe();
  }, [executeBootProbe]);

  const refreshSession = useCallback(async () => {
    try {
      const me = await authApi.me();
      syncCsrf(me.csrf_token);
      setAdmin(me.admin);
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) {
        clearSession({ preserveReturnUrl: true });
      }
    }
  }, [clearSession, syncCsrf]);

  useEffect(() => {
    configureApiClient({
      onUnauthorized: () => {
        clearSession({ preserveReturnUrl: true });
      },
      onCsrfRotated: (token) => {
        setCsrfTokenState(token);
      },
      onSyncWarning: (warning) => {
        onSyncWarning?.(warning);
      },
      onStepUpRequired: () => requestStepUp(),
    });
  }, [clearSession, onSyncWarning, requestStepUp]);

  useEffect(() => {
    if (skipInitialBoot) return;
    let active = true;

    void authApi
      .health()
      .then((nextHealth) => {
        if (!active) return;
        setHealth(nextHealth);
        return authApi.me();
      })
      .then((me) => {
        if (!active || !me) return;
        syncCsrf(me.csrf_token);
        setAdmin(me.admin);
        setTotpChallengeState(null);
        suppressReturnUrlRef.current = false;
        setSuppressReturnUrlRedirect(false);
        statusRef.current = 'authenticated';
        setStatus('authenticated');
      })
      .catch((err: unknown) => {
        if (!active) return;
        if (err instanceof ApiError && err.status === 401) {
          clearCsrfToken();
          setCsrfTokenState(null);
          setAdmin(null);
          suppressReturnUrlRef.current = false;
          setSuppressReturnUrlRedirect(false);
          const captured = captureReturnUrl();
          if (captured) {
            setReturnUrl(captured);
          }
          statusRef.current = 'unauthenticated';
          setStatus('unauthenticated');
          return;
        }
        const msg = err instanceof Error ? err.message : 'Control plane unreachable';
        setBootError(msg);
        statusRef.current = 'unreachable';
        setStatus('unreachable');
      });

    return () => {
      active = false;
    };
  }, [skipInitialBoot, syncCsrf]);

  const value = useMemo<AuthContextValue>(() => {
    const role = admin?.role ?? null;
    const isOwner = isOwnerRole(role);
    const isOperator = isOperatorRole(role);
    const isViewer = isViewerRole(role);
    return {
      status,
      admin,
      role,
      isOwner,
      isOperator,
      isViewer,
      canMutate: isOperator,
      csrfToken,
      totpChallenge,
      health,
      bootError,
      returnUrl,
      suppressReturnUrlRedirect,
      retryBoot,
      refreshSession,
      setSession,
      setTotpChallenge,
      clearSession,
      clearReturnUrl,
      clearReturnUrlSuppression,
      syncCsrf,
    };
  }, [
    status,
    admin,
    csrfToken,
    totpChallenge,
    health,
    bootError,
    returnUrl,
    suppressReturnUrlRedirect,
    retryBoot,
    refreshSession,
    setSession,
    setTotpChallenge,
    clearSession,
    clearReturnUrl,
    clearReturnUrlSuppression,
    syncCsrf,
  ]);

  return (
    <AuthContext.Provider value={value}>
      {children}
      {stepUpOpen ? (
        <Suspense fallback={null}>
          <StepUpDialog
            open={stepUpOpen}
            requiresTotp={Boolean(admin?.totp_enabled)}
            username={admin?.username}
            onSuccess={() => settleStepUp(true)}
            onCancel={() => settleStepUp(false)}
          />
        </Suspense>
      ) : null}
    </AuthContext.Provider>
  );
}

// eslint-disable-next-line react-refresh/only-export-components
export function useAuth(): AuthContextValue {
  const ctx = useContext(AuthContext);
  if (!ctx) {
    throw new Error('useAuth must be used within an AuthProvider');
  }
  return ctx;
}

export interface OptionalAuthState {
  admin: Schemas['AdminIdentity'] | null;
  role: Schemas['AdminRole'] | null;
  isOwner: boolean;
  isOperator: boolean;
  isViewer: boolean;
  canMutate: boolean;
}

const DEFAULT_OPTIONAL_AUTH: OptionalAuthState = {
  admin: null,
  role: null,
  isOwner: true,
  isOperator: true,
  isViewer: false,
  canMutate: true,
};

const BOOTING_OPTIONAL_AUTH: OptionalAuthState = {
  admin: null,
  role: null,
  isOwner: false,
  isOperator: false,
  isViewer: false,
  canMutate: false,
};

// eslint-disable-next-line react-refresh/only-export-components
export function useOptionalAuth(): OptionalAuthState {
  const ctx = useContext(AuthContext);
  if (!ctx) {
    return DEFAULT_OPTIONAL_AUTH;
  }
  if (ctx.status === 'booting') {
    return BOOTING_OPTIONAL_AUTH;
  }
  if (!ctx.admin) {
    return DEFAULT_OPTIONAL_AUTH;
  }
  return {
    admin: ctx.admin,
    role: ctx.role,
    isOwner: ctx.isOwner,
    isOperator: ctx.isOperator,
    isViewer: ctx.isViewer,
    canMutate: ctx.canMutate,
  };
}
