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
import { ApiError, clearCsrfToken, configureApiClient, setCsrfToken } from '@/api/client';
import type { Schemas } from '@/api/types';
import { authApi } from '../api/auth.queries';
import { isOperatorRole, isOwnerRole, isViewerRole } from '../model/rbac';
import { BOOTING_OPTIONAL_AUTH, DEFAULT_OPTIONAL_AUTH, captureReturnUrl } from './authContextHelpers';
import type {
  AuthContextValue,
  AuthProviderProps,
  AuthStatus,
  OptionalAuthState,
  TotpChallengeState,
} from './authContextHelpers';

export type { AuthContextValue, AuthProviderProps, AuthStatus, OptionalAuthState, TotpChallengeState };

const StepUpDialog = lazy(() => import('../ui/StepUpDialog').then((m) => ({ default: m.StepUpDialog })));

const AuthContext = createContext<AuthContextValue | null>(null);

export interface ExtendedAuthProviderProps extends AuthProviderProps {
  initialElevatedUntil?: string | null;
  initialRecoveryCodesRemaining?: number;
}

export function AuthProvider({
  children,
  skipInitialBoot = false,
  initialAdmin = null,
  initialElevatedUntil = null,
  initialRecoveryCodesRemaining = 0,
  onSyncWarning,
  onSessionCleared,
}: ExtendedAuthProviderProps) {
  const initialStatus: AuthStatus = initialAdmin
    ? 'authenticated'
    : skipInitialBoot
      ? 'unauthenticated'
      : 'booting';
  const [status, setStatus] = useState<AuthStatus>(initialStatus);
  const [admin, setAdmin] = useState<Schemas['AdminIdentity'] | null>(initialAdmin);
  const [csrfToken, setCsrfTokenState] = useState<string | null>(null);
  const [elevatedUntil, setElevatedUntilState] = useState<string | null>(initialElevatedUntil);
  const [recoveryCodesRemaining, setRecoveryCodesRemainingState] = useState<number>(
    initialRecoveryCodesRemaining,
  );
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

  const setElevatedUntil = useCallback((expiresAt: string | null) => {
    setElevatedUntilState(expiresAt && expiresAt.trim().length > 0 ? expiresAt : null);
  }, []);

  const setRecoveryCodesRemaining = useCallback((count: number) => {
    setRecoveryCodesRemainingState(Math.max(0, Math.floor(count)));
  }, []);

  const applyMeState = useCallback((me: Schemas['MeResponse']) => {
    setCsrfToken(me.csrf_token);
    setCsrfTokenState(me.csrf_token);
    setAdmin(me.admin);
    setElevatedUntilState(me.elevated_until && me.elevated_seconds_remaining > 0 ? me.elevated_until : null);
    setRecoveryCodesRemainingState(Math.max(0, me.recovery_codes_remaining ?? 0));
  }, []);

  const settleStepUp = useCallback((verified: boolean, expiresAt?: string) => {
    if (verified && expiresAt) {
      setElevatedUntilState(expiresAt);
    }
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

  const lockStepUp = useCallback(async () => {
    await authApi.lockStepUp();
    setElevatedUntilState(null);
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
      setElevatedUntilState(null);
      setRecoveryCodesRemainingState(0);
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
      applyMeState(me);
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
        setElevatedUntilState(null);
        setRecoveryCodesRemainingState(0);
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
  }, [applyMeState]);

  const retryBoot = useCallback(async () => {
    statusRef.current = 'booting';
    setStatus('booting');
    setBootError(null);
    await executeBootProbe();
  }, [executeBootProbe]);

  const refreshSession = useCallback(async () => {
    try {
      const me = await authApi.me();
      applyMeState(me);
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) {
        clearSession({ preserveReturnUrl: true });
      }
    }
  }, [applyMeState, clearSession]);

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
        applyMeState(me);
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
          setElevatedUntilState(null);
          setRecoveryCodesRemainingState(0);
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
  }, [applyMeState, skipInitialBoot]);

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
      elevatedUntil,
      recoveryCodesRemaining,
      totpChallenge,
      health,
      bootError,
      returnUrl,
      suppressReturnUrlRedirect,
      retryBoot,
      refreshSession,
      setSession,
      setElevatedUntil,
      setRecoveryCodesRemaining,
      lockStepUp,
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
    elevatedUntil,
    recoveryCodesRemaining,
    totpChallenge,
    health,
    bootError,
    returnUrl,
    suppressReturnUrlRedirect,
    retryBoot,
    refreshSession,
    setSession,
    setElevatedUntil,
    setRecoveryCodesRemaining,
    lockStepUp,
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
            onSuccess={(expiresAt) => settleStepUp(true, expiresAt)}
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

// eslint-disable-next-line react-refresh/only-export-components
export function useOptionalAuth(): OptionalAuthState {
  const ctx = useContext(AuthContext);
  if (!ctx) {
    return DEFAULT_OPTIONAL_AUTH;
  }
  if (!ctx.admin) {
    return BOOTING_OPTIONAL_AUTH;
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
