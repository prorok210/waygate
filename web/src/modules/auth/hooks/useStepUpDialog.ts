import { useCallback, useState } from 'react';
import { ApiError } from '@/api/client';
import type { Schemas } from '@/api/types';
import { useI18n } from '@/i18n';
import { authApi } from '../api/auth.queries';

export interface StepUpDialogError {
  code: string;
  message: string;
  retryAfterSec?: number;
}

export interface UseStepUpDialogOptions {
  requiresTotp: boolean;
  onVerify?: (payload: Schemas['StepUpRequest']) => Promise<Schemas['StepUpResponse'] | void>;
  onSuccess: (expiresAt?: string) => void;
  onCancel: () => void;
}

export function useStepUpDialog({ requiresTotp, onVerify, onSuccess, onCancel }: UseStepUpDialogOptions) {
  const { t } = useI18n();
  const [password, setPassword] = useState('');
  const [totpCode, setTotpCode] = useState('');
  const [passwordError, setPasswordError] = useState<string | undefined>(undefined);
  const [totpError, setTotpError] = useState<string | undefined>(undefined);
  const [apiError, setApiError] = useState<StepUpDialogError | null>(null);
  const [isPending, setIsPending] = useState(false);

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
      if (!nextOpen && !isPending) {
        onCancel();
      }
    },
    [isPending, onCancel],
  );

  const submitStepUp = useCallback(async () => {
    if (isPending) return;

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
  }, [isPending, onSuccess, onVerify, password, requiresTotp, t, totpCode]);

  return {
    password,
    totpCode,
    passwordError,
    totpError,
    apiError,
    isPending,
    handlePasswordChange,
    handleTotpChange,
    handleOpenChange,
    submitStepUp,
  };
}
