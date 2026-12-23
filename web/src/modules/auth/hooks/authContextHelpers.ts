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
  totpChallenge: TotpChallengeState | null;
  health: Schemas['HealthResponse'] | null;
  bootError: string | null;
  returnUrl: string | null;
  suppressReturnUrlRedirect: boolean;
  retryBoot: () => Promise<void>;
  refreshSession: () => Promise<void>;
  setSession: (admin: Schemas['AdminIdentity'], csrfToken: string) => void;
  setElevatedUntil: (expiresAt: string | null) => void;
  setRecoveryCodesRemaining: (count: number) => void;
  lockStepUp: () => Promise<void>;
  setTotpChallenge: (challenge: TotpChallengeState | null) => void;
  clearSession: (options?: { preserveReturnUrl?: boolean }) => void;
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
