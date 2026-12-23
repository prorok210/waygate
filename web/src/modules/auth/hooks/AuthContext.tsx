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
import {
  BOOTING_OPTIONAL_AUTH,
  DEFAULT_OPTIONAL_AUTH,
  captureReturnUrl,
  extractAuthErrorMessage,
  resetUnauthenticatedState,
} from './authContextHelpers';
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
  initialPasskeysEnabled?: boolean;
  initialPasskeysCount?: number;
}

export function AuthProvider({
  children,
  skipInitialBoot = false,
  initialAdmin = null,
  initialElevatedUntil = null,
  initialRecoveryCodesRemaining = 0,
  initialPasskeysEnabled = false,
  initialPasskeysCount = 0,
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
  const [recoveryCodesRemaining, setRecoveryCodesRemainingState] = useState(initialRecoveryCodesRemaining);
  const [passkeysEnabled, setPasskeysEnabled] = useState(initialPasskeysEnabled);
  const [passkeysCount, setPasskeysCountState] = useState(initialPasskeysCount);
  const [isSoftLocked, setIsSoftLocked] = useState(false);
  const [totpChallenge, setTotpChallengeState] = useState<TotpChallengeState | null>(null);
  const [health, setHealth] = useState<Schemas['HealthResponse'] | null>(null);
  const [bootError, setBootError] = useState<string | null>(null);
  const [returnUrl, setReturnUrl] = useState<string | null>(null);
  const [suppressReturnUrlRedirect, setSuppressReturnUrlRedirect] = useState(false);
  const [stepUpOpen, setStepUpOpen] = useState(false);

  const statusRef = useRef<AuthStatus>(initialStatus);
  const adminRef = useRef<Schemas['AdminIdentity'] | null>(initialAdmin);
  const suppressReturnUrlRef = useRef(false);
  const stepUpPromiseRef = useRef<Promise<boolean> | null>(null);
  const stepUpResolveRef = useRef<((verified: boolean) => void) | null>(null);

  const setElevatedUntil = useCallback((expiresAt: string | null) => {
    setElevatedUntilState(expiresAt && expiresAt.trim().length > 0 ? expiresAt : null);
  }, []);
  const setRecoveryCodesRemaining = useCallback((count: number) => {
    setRecoveryCodesRemainingState(Math.max(0, Math.floor(count)));
  }, []);
  const setPasskeysCount = useCallback((count: number) => {
    setPasskeysCountState(Math.max(0, Math.floor(count)));
  }, []);

  const applyMeState = useCallback((me: Schemas['MeResponse']) => {
    setCsrfToken(me.csrf_token);
    setCsrfTokenState(me.csrf_token);
    adminRef.current = me.admin;
    setAdmin(me.admin);
    setElevatedUntilState(me.elevated_until && me.elevated_seconds_remaining > 0 ? me.elevated_until : null);
    setRecoveryCodesRemainingState(Math.max(0, me.recovery_codes_remaining ?? 0));
    setPasskeysEnabled(Boolean(me.passkeys_enabled));
    setPasskeysCountState(Math.max(0, me.passkeys_count ?? 0));
  }, []);

  const settleStepUp = useCallback((verified: boolean, expiresAt?: string) => {
    if (verified && expiresAt) setElevatedUntilState(expiresAt);
    const resolve = stepUpResolveRef.current;
    stepUpResolveRef.current = null;
    stepUpPromiseRef.current = null;
    setStepUpOpen(false);
    resolve?.(verified);
  }, []);

  const requestStepUp = useCallback((): Promise<boolean> => {
    if (stepUpPromiseRef.current) return stepUpPromiseRef.current;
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
    adminRef.current = nextAdmin;
    setAdmin(nextAdmin);
    setIsSoftLocked(false);
    setTotpChallengeState(null);
    setBootError(null);
    suppressReturnUrlRef.current = false;
    setSuppressReturnUrlRedirect(false);
    statusRef.current = 'authenticated';
    setStatus('authenticated');
  }, []);

  const unlockSession = useCallback((nextAdmin: Schemas['AdminIdentity'], nextCsrfToken: string) => {
    const prevId = adminRef.current?.id ?? null;
    const switchedAdmin = prevId !== null && prevId !== nextAdmin.id;
    setCsrfToken(nextCsrfToken);
    setCsrfTokenState(nextCsrfToken);
    adminRef.current = nextAdmin;
    setAdmin(nextAdmin);
    setElevatedUntilState(null);
    if (switchedAdmin) {
      setRecoveryCodesRemainingState(0);
      setPasskeysCountState(0);
    }
    setIsSoftLocked(false);
    setTotpChallengeState(null);
    statusRef.current = 'authenticated';
    setStatus('authenticated');
    return { switchedAdmin };
  }, []);

  const triggerSoftLock = useCallback(() => {
    if (statusRef.current !== 'authenticated' || !adminRef.current) return;
    settleStepUp(false);
    setIsSoftLocked(true);
  }, [settleStepUp]);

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
      adminRef.current = null;
      setAdmin(null);
      setIsSoftLocked(false);
      setElevatedUntilState(null);
      setRecoveryCodesRemainingState(0);
      setPasskeysCountState(0);
      setTotpChallengeState(null);
      if (options?.preserveReturnUrl) {
        if (!(statusRef.current === 'unauthenticated' && suppressReturnUrlRef.current)) {
          suppressReturnUrlRef.current = false;
          setSuppressReturnUrlRedirect(false);
          const captured = captureReturnUrl();
          if (captured) setReturnUrl(captured);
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

  const clearReturnUrl = useCallback(() => setReturnUrl(null), []);
  const clearReturnUrlSuppression = useCallback(() => {
    suppressReturnUrlRef.current = false;
    setSuppressReturnUrlRedirect(false);
  }, []);

  const handleBootFailure = useCallback((err: unknown, phase: 'health' | 'me') => {
    if (phase === 'me' && err instanceof ApiError && err.status === 401) {
      resetUnauthenticatedState({
        clearCsrf: clearCsrfToken,
        setCsrfTokenState,
        setAdmin,
        setElevatedUntilState,
        setRecoveryCodesRemainingState,
        setPasskeysCountState,
        setReturnUrl,
        setSuppressReturnUrlRedirect,
        setStatus,
        adminRef,
        suppressReturnUrlRef,
        statusRef,
      });
      return;
    }
    setBootError(extractAuthErrorMessage(err));
    statusRef.current = 'unreachable';
    setStatus('unreachable');
  }, []);

  const executeBootProbe = useCallback(async () => {
    try {
      const nextHealth = await authApi.health();
      setHealth(nextHealth);
      setPasskeysEnabled(Boolean(nextHealth.passkeys_enabled));
    } catch (err) {
      handleBootFailure(err, 'health');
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
      handleBootFailure(err, 'me');
    }
  }, [applyMeState, handleBootFailure]);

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
        if (statusRef.current === 'authenticated' && adminRef.current) {
          triggerSoftLock();
          return;
        }
        clearSession({ preserveReturnUrl: true });
      }
    }
  }, [applyMeState, clearSession, triggerSoftLock]);

  useEffect(() => {
    configureApiClient({
      onUnauthorized: () => {
        if (statusRef.current === 'authenticated' && adminRef.current) {
          triggerSoftLock();
          return;
        }
        clearSession({ preserveReturnUrl: true });
      },
      onCsrfRotated: (token) => setCsrfTokenState(token),
      onSyncWarning: (warning) => onSyncWarning?.(warning),
      onStepUpRequired: () => requestStepUp(),
    });
  }, [clearSession, onSyncWarning, requestStepUp, triggerSoftLock]);

  useEffect(() => {
    if (skipInitialBoot) return;
    let active = true;
    void authApi
      .health()
      .then((nextHealth) => {
        if (!active) return;
        setHealth(nextHealth);
        setPasskeysEnabled(Boolean(nextHealth.passkeys_enabled));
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
        handleBootFailure(err, 'me');
      });
    return () => {
      active = false;
    };
  }, [applyMeState, handleBootFailure, skipInitialBoot]);

  const value = useMemo<AuthContextValue>(() => {
    const role = admin?.role ?? null;
    const isOperator = isOperatorRole(role);
    return {
      status,
      admin,
      role,
      isOwner: isOwnerRole(role),
      isOperator,
      isViewer: isViewerRole(role),
      canMutate: isOperator,
      csrfToken,
      elevatedUntil,
      recoveryCodesRemaining,
      passkeysEnabled,
      passkeysCount,
      isSoftLocked,
      totpChallenge,
      health,
      bootError,
      returnUrl,
      suppressReturnUrlRedirect,
      retryBoot,
      refreshSession,
      setSession,
      unlockSession,
      setElevatedUntil,
      setRecoveryCodesRemaining,
      setPasskeysCount,
      lockStepUp,
      setTotpChallenge,
      clearSession,
      triggerSoftLock,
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
    passkeysEnabled,
    passkeysCount,
    isSoftLocked,
    totpChallenge,
    health,
    bootError,
    returnUrl,
    suppressReturnUrlRedirect,
    retryBoot,
    refreshSession,
    setSession,
    unlockSession,
    setElevatedUntil,
    setRecoveryCodesRemaining,
    setPasskeysCount,
    lockStepUp,
    setTotpChallenge,
    clearSession,
    triggerSoftLock,
    clearReturnUrl,
    clearReturnUrlSuppression,
    syncCsrf,
  ]);

  return (
    <AuthContext.Provider value={value}>
      {children}
      {stepUpOpen && !isSoftLocked ? (
        <Suspense fallback={null}>
          <StepUpDialog
            open={stepUpOpen}
            requiresTotp={Boolean(admin?.totp_enabled)}
            passkeysAvailable={passkeysEnabled && passkeysCount > 0}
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
  if (!ctx) throw new Error('useAuth must be used within an AuthProvider');
  return ctx;
}

// eslint-disable-next-line react-refresh/only-export-components
export function useOptionalAuth(): OptionalAuthState {
  const ctx = useContext(AuthContext);
  if (!ctx) return DEFAULT_OPTIONAL_AUTH;
  if (!ctx.admin) return BOOTING_OPTIONAL_AUTH;
  return {
    admin: ctx.admin,
    role: ctx.role,
    isOwner: ctx.isOwner,
    isOperator: ctx.isOperator,
    isViewer: ctx.isViewer,
    canMutate: ctx.canMutate,
  };
}
