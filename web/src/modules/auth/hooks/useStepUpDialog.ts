import { useCallback, useState } from 'react';
import { ApiError } from '@/api/client';
import type { Schemas } from '@/api/types';
import type { InlineAlertSeverity } from '@/common/ui';
import { getPasskeyAssertion, isPasskeyCancelledError, isWebAuthnSupported } from '@/common/webauthn';
import { useI18n } from '@/i18n';
import { authApi } from '../api/auth.queries';

export interface StepUpDialogError {
  severity?: InlineAlertSeverity;
  code: string;
  message: string;
  retryAfterSec?: number;
}

export interface UseStepUpDialogOptions {
  requiresTotp: boolean;
  passkeysAvailable?: boolean;
  onVerify?: (payload: Schemas['StepUpRequest']) => Promise<Schemas['StepUpResponse'] | void>;
  onPasskeyVerify?: () => Promise<Schemas['StepUpResponse'] | void>;
  onSuccess: (expiresAt?: string) => void;
  onCancel: () => void;
}

export function useStepUpDialog({
  requiresTotp,
  passkeysAvailable = false,
  onVerify,
  onPasskeyVerify,
  onSuccess,
  onCancel,
}: UseStepUpDialogOptions) {
  const { t } = useI18n();
  const [password, setPassword] = useState('');
  const [totpCode, setTotpCode] = useState('');
  const [passwordError, setPasswordError] = useState<string | undefined>(undefined);
  const [totpError, setTotpError] = useState<string | undefined>(undefined);
  const [apiError, setApiError] = useState<StepUpDialogError | null>(null);
  const [isPending, setIsPending] = useState(false);
  const [passkeyPending, setPasskeyPending] = useState(false);

  const canUsePasskey = passkeysAvailable && (Boolean(onPasskeyVerify) || isWebAuthnSupported());
  const busy = isPending || passkeyPending;

  const handlePasswordChange = useCallback((value: string) => {
    setPassword(value);
    setPasswordError(undefined);
    setApiError(null);
  }, []);

  const handleTotpChange = useCallback((value: string) => {
    setTotpCode(value);
    setTotpError(undefined);
    setApiError(null);
  }, []);

  const handleOpenChange = useCallback(
    (nextOpen: boolean) => {
      if (!nextOpen && !busy) {
        onCancel();
      }
    },
    [busy, onCancel],
  );

  const submitPasskeyStepUp = useCallback(async () => {
    if (busy || !canUsePasskey) return;
    setPasskeyPending(true);
    setApiError(null);
    try {
      const res = onPasskeyVerify
        ? await onPasskeyVerify()
        : await (async () => {
            const begin = await authApi.beginPasskeyStepUp();
            const credential = await getPasskeyAssertion(begin.options);
            return authApi.finishPasskeyStepUp({
              challenge_token: begin.challenge_token,
              credential,
            });
          })();
      onSuccess(res?.elevated_until ?? res?.step_up_expires_at);
    } catch (err) {
      if (isPasskeyCancelledError(err)) {
        setApiError({ severity: 'info', message: t('auth.passkeyCancelled'), code: '' });
      } else if (err instanceof ApiError) {
        setApiError({
          severity: err.status === 429 ? 'warning' : 'error',
          code: err.status === 429 ? t('auth.rateLimitedCode') : err.code.toUpperCase(),
          message:
            err.code === 'passkey_clone_detected'
              ? t('auth.passkeyCloneWarning')
              : err.code === 'passkeys_disabled'
                ? t('auth.passkeyDisabled')
                : err.code === 'invalid_challenge'
                  ? t('auth.passkeyInvalidChallenge')
                  : err.code === 'no_passkeys'
                    ? t('auth.passkeyNoneRegistered')
                    : err.status === 429
                      ? t('auth.tooManyVerifyAttempts')
                      : t('auth.passkeyFailed'),
          retryAfterSec: err.retryAfterSec ?? undefined,
        });
      } else {
        setApiError({ severity: 'error', code: '', message: t('auth.passkeyFailed') });
      }
    } finally {
      setPasskeyPending(false);
    }
  }, [busy, canUsePasskey, onPasskeyVerify, onSuccess, t]);

  const submitStepUp = useCallback(async () => {
    if (busy) return;

    let valid = true;
    if (password.length === 0) {
      setPasswordError(t('auth.passwordRequiredError'));
      valid = false;
    }
    const trimmedCode = totpCode.trim();
    if (requiresTotp && trimmedCode.length === 0) {
      setTotpError(t('auth.stepUpTotpRequiredError'));
      valid = false;
    }
    if (!valid) return;

    setIsPending(true);
    setApiError(null);
    const payload: Schemas['StepUpRequest'] = requiresTotp
      ? { password, totp_code: trimmedCode }
      : { password };

    try {
      const res = onVerify ? await onVerify(payload) : await authApi.stepUp(payload);
      onSuccess(res?.elevated_until ?? res?.step_up_expires_at);
    } catch (err) {
      if (err instanceof ApiError) {
        if (err.code === 'invalid_credentials') {
          setPasswordError(t('auth.stepUpInvalidPassword'));
        } else if (err.code === 'totp_replayed') {
          setTotpError(t('auth.totpReplayedMessage'));
        } else if (err.code === 'invalid_totp') {
          setTotpError(t('auth.invalidCodeMessage'));
        } else if (err.status === 429 || err.code === 'rate_limited') {
          setApiError({
            code: t('auth.rateLimitedCode'),
            message: t('auth.tooManyVerifyAttempts'),
            retryAfterSec: err.retryAfterSec ?? undefined,
          });
        } else if (err.status === 503 && err.code === 'service_busy') {
          setApiError({
            code: t('auth.authBusyCode'),
            message: t('auth.serviceBusyMessage'),
            retryAfterSec: err.retryAfterSec ?? undefined,
          });
        } else {
          setApiError({
            code: err.code.toUpperCase(),
            message: err.error || t('auth.stepUpFailed'),
            retryAfterSec: err.retryAfterSec ?? undefined,
          });
        }
      } else {
        setApiError({
          code: t('auth.networkErrorCode'),
          message: t('auth.networkErrorMessage'),
        });
      }
    } finally {
      setIsPending(false);
    }
  }, [busy, onSuccess, onVerify, password, requiresTotp, t, totpCode]);

  return {
    password,
    totpCode,
    passwordError,
    totpError,
    apiError,
    isPending,
    passkeyPending,
    canUsePasskey,
    busy,
    handlePasswordChange,
    handleTotpChange,
    handleOpenChange,
    submitStepUp,
    submitPasskeyStepUp,
  };
}
