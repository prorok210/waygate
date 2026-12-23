import type { ReactNode } from 'react';
import type { Schemas } from '@/api/types';
import { isSubpathMockMode } from '@/common/router';
import { isAuthPath } from '../model/returnUrl';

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
  elevatedUntil: string | null;
  recoveryCodesRemaining: number;
  passkeysEnabled: boolean;
  passkeysCount: number;
  isSoftLocked: boolean;
  totpChallenge: TotpChallengeState | null;
  health: Schemas['HealthResponse'] | null;
  bootError: string | null;
  returnUrl: string | null;
  suppressReturnUrlRedirect: boolean;
  retryBoot: () => Promise<void>;
  refreshSession: () => Promise<void>;
  setSession: (admin: Schemas['AdminIdentity'], csrfToken: string) => void;
  unlockSession: (admin: Schemas['AdminIdentity'], csrfToken: string) => { switchedAdmin: boolean };
  setElevatedUntil: (expiresAt: string | null) => void;
  setRecoveryCodesRemaining: (count: number) => void;
  setPasskeysCount: (count: number) => void;
  lockStepUp: () => Promise<void>;
  setTotpChallenge: (challenge: TotpChallengeState | null) => void;
  clearSession: (options?: { preserveReturnUrl?: boolean }) => void;
  triggerSoftLock: () => void;
  clearReturnUrl: () => void;
  clearReturnUrlSuppression: () => void;
  syncCsrf: (token: string) => void;
}

export interface AuthProviderProps {
  children: ReactNode;
  skipInitialBoot?: boolean;
  initialAdmin?: Schemas['AdminIdentity'] | null;
  onSyncWarning?: (warning: string) => void;
  onSessionCleared?: () => void;
}

export interface OptionalAuthState {
  admin: Schemas['AdminIdentity'] | null;
  role: Schemas['AdminRole'] | null;
  isOwner: boolean;
  isOperator: boolean;
  isViewer: boolean;
  canMutate: boolean;
}

export const DEFAULT_OPTIONAL_AUTH: OptionalAuthState = {
  admin: null,
  role: null,
  isOwner: true,
  isOperator: true,
  isViewer: false,
  canMutate: true,
};

export const BOOTING_OPTIONAL_AUTH: OptionalAuthState = {
  admin: null,
  role: null,
  isOwner: false,
  isOperator: false,
  isViewer: false,
  canMutate: false,
};

export function captureReturnUrl(): string | null {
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

export function extractAuthErrorMessage(err: unknown): string {
  return err instanceof Error ? err.message : 'Control plane unreachable';
}

export function resetUnauthenticatedState(setters: {
  clearCsrf: () => void;
  setCsrfTokenState: (v: string | null) => void;
  setAdmin: (v: Schemas['AdminIdentity'] | null) => void;
  setElevatedUntilState: (v: string | null) => void;
  setRecoveryCodesRemainingState: (v: number) => void;
  setPasskeysCountState: (v: number) => void;
  setReturnUrl: (v: string | null) => void;
  setSuppressReturnUrlRedirect: (v: boolean) => void;
  setStatus: (v: AuthStatus) => void;
  adminRef: { current: Schemas['AdminIdentity'] | null };
  suppressReturnUrlRef: { current: boolean };
  statusRef: { current: AuthStatus };
}): void {
  setters.clearCsrf();
  setters.setCsrfTokenState(null);
  setters.adminRef.current = null;
  setters.setAdmin(null);
  setters.setElevatedUntilState(null);
  setters.setRecoveryCodesRemainingState(0);
  setters.setPasskeysCountState(0);
  setters.suppressReturnUrlRef.current = false;
  setters.setSuppressReturnUrlRedirect(false);
  const captured = captureReturnUrl();
  if (captured) {
    setters.setReturnUrl(captured);
  }
  setters.statusRef.current = 'unauthenticated';
  setters.setStatus('unauthenticated');
}
