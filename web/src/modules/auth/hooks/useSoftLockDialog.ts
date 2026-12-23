import { useCallback, useState } from 'react';
import { ApiError } from '@/api/client';
import type { Schemas } from '@/api/types';
import type { InlineAlertSeverity } from '@/common/ui';
import { getPasskeyAssertion, isPasskeyCancelledError, isWebAuthnSupported } from '@/common/webauthn';
import { useI18n } from '@/i18n';
import { authApi } from '../api/auth.queries';

export interface SoftLockError {
  severity?: InlineAlertSeverity;
  code?: string;
  message: string;
  retryAfterSec?: number;
}

export interface UseSoftLockDialogOptions {
  initialUsername: string;
  passkeysEnabled: boolean;
  onUnlock: (admin: Schemas['AdminIdentity'], csrfToken: string) => void;
}

export function useSoftLockDialog({ initialUsername, passkeysEnabled, onUnlock }: UseSoftLockDialogOptions) {
  const { t } = useI18n();
  const [username, setUsername] = useState(initialUsername);
  const [password, setPassword] = useState('');
  const [totpCode, setTotpCode] = useState('');
  const [challengeToken, setChallengeToken] = useState<string | null>(null);
  const [error, setError] = useState<SoftLockError | null>(null);
  const [isPending, setIsPending] = useState(false);
  const [passkeyPending, setPasskeyPending] = useState(false);

  const canUsePasskey = passkeysEnabled && isWebAuthnSupported() && !challengeToken;

  const resetToCredentials = useCallback(() => {
    setChallengeToken(null);
    setTotpCode('');
    setError(null);
  }, []);

  const submitCredentials = useCallback(async () => {
    if (isPending || passkeyPending) return;
    const trimmedUser = username.trim();
    if (trimmedUser.length < 2) {
      setError({ message: t('auth.usernameRangeError') });
      return;
    }
    if (password.length === 0) {
      setError({ message: t('auth.passwordRequiredError') });
      return;
    }

    setIsPending(true);
    setError(null);
    try {
      const res = await authApi.login({ username: trimmedUser, password });
      if (res.totp_required && res.challenge_token) {
        setChallengeToken(res.challenge_token);
        setPassword('');
        return;
      }
      if (res.authenticated && res.admin && res.csrf_token) {
        setPassword('');
        onUnlock(res.admin, res.csrf_token);
        return;
      }
      setError({ code: t('auth.authErrorCode'), message: t('auth.unexpectedAuthResponse') });
    } catch (err) {
      if (err instanceof ApiError) {
        setError({
          severity: err.status === 429 ? 'warning' : 'error',
          code: err.status === 429 ? t('auth.rateLimitedCode') : err.code.toUpperCase(),
          message:
            err.status === 429
              ? t('auth.tooManyAttempts')
              : err.status === 401
                ? t('auth.invalidCredentials')
                : t('auth.authError'),
          retryAfterSec: err.retryAfterSec ?? undefined,
        });
      } else {
        setError({
          severity: 'error',
          code: t('auth.networkErrorCode'),
          message: t('auth.networkErrorMessage'),
        });
      }
    } finally {
      setIsPending(false);
    }
  }, [isPending, onUnlock, passkeyPending, password, t, username]);

  const submitTotp = useCallback(async () => {
    if (isPending || passkeyPending || !challengeToken) return;
    const cleanCode = totpCode.trim();
    if (cleanCode.length === 0) {
      setError({ message: t('auth.stepUpTotpRequiredError') });
      return;
    }
    setIsPending(true);
    setError(null);
    try {
      const res = await authApi.verifyTotp({ challenge_token: challengeToken, code: cleanCode });
      if (res.authenticated && res.admin && res.csrf_token) {
        setTotpCode('');
        setChallengeToken(null);
        onUnlock(res.admin, res.csrf_token);
        return;
      }
      setError({ code: t('auth.authErrorCode'), message: t('auth.unexpectedVerifyResponse') });
    } catch (err) {
      if (err instanceof ApiError) {
        setError({
          severity: err.status === 429 ? 'warning' : 'error',
          code: err.status === 429 ? t('auth.rateLimitedCode') : err.code.toUpperCase(),
          message:
            err.status === 429
              ? t('auth.tooManyVerifyAttempts')
              : err.code === 'invalid_challenge'
                ? t('auth.challengeExpiredMessage')
                : t('auth.totpInvalid'),
          retryAfterSec: err.retryAfterSec ?? undefined,
        });
      } else {
        setError({
          severity: 'error',
          code: t('auth.networkErrorCode'),
          message: t('auth.networkErrorMessage'),
        });
      }
    } finally {
      setIsPending(false);
    }
  }, [challengeToken, isPending, onUnlock, passkeyPending, t, totpCode]);

  const submitPasskey = useCallback(async () => {
    if (isPending || passkeyPending || !canUsePasskey) return;
    setPasskeyPending(true);
    setError(null);
    try {
      const begin = await authApi.beginPasskeyLogin();
      const credential = await getPasskeyAssertion(begin.options);
      const res = await authApi.finishPasskeyLogin({
        challenge_token: begin.challenge_token,
        credential,
      });
      if (res.authenticated && res.admin && res.csrf_token) {
        setPassword('');
        onUnlock(res.admin, res.csrf_token);
        return;
      }
      setError({ code: t('auth.authErrorCode'), message: t('auth.unexpectedAuthResponse') });
    } catch (err) {
      if (isPasskeyCancelledError(err)) {
        setError({ severity: 'info', message: t('auth.passkeyCancelled') });
      } else if (err instanceof ApiError) {
        setError({
          severity: err.status === 429 ? 'warning' : 'error',
          code: err.status === 429 ? t('auth.rateLimitedCode') : err.code.toUpperCase(),
          message:
            err.status === 429
              ? t('auth.tooManyAttempts')
              : err.code === 'passkey_clone_detected'
                ? t('auth.passkeyCloneWarning')
                : err.code === 'passkeys_disabled'
                  ? t('auth.passkeyDisabled')
                  : err.code === 'invalid_challenge'
                    ? t('auth.passkeyInvalidChallenge')
                    : t('auth.passkeyFailed'),
          retryAfterSec: err.retryAfterSec ?? undefined,
        });
      } else {
        setError({ severity: 'error', message: t('auth.passkeyFailed') });
      }
    } finally {
      setPasskeyPending(false);
    }
  }, [canUsePasskey, isPending, onUnlock, passkeyPending, t]);

  return {
    username,
    password,
    totpCode,
    challengeToken,
    error,
    isPending,
    passkeyPending,
    canUsePasskey,
    setUsername: (next: string) => {
      setUsername(next);
      setError(null);
    },
    setPassword: (next: string) => {
      setPassword(next);
      setError(null);
    },
    setTotpCode: (next: string) => {
      setTotpCode(next);
      setError(null);
    },
    resetToCredentials,
    submitCredentials,
    submitTotp,
    submitPasskey,
  };
}
