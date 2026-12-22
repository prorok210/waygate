import { useEffect, useState } from 'react';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { ApiError } from '@/api/client';
import { useToast } from '@/common/ui';
import { useI18n } from '@/i18n';
import { authKeys, useAuth } from '@/modules/auth';
import { accountMutations } from '../api/account.mutations';
import { accountKeys } from '../api/account.queries';
import { getCodePointLength, getUtf8ByteLength, validateNewPassword } from '../model/accountUtils';
import type { AccountPasswordValidationError } from '../model/accountUtils';

export interface ChangePasswordFieldErrors {
  current?: string;
  next?: string;
  confirm?: string;
  totp?: string;
}

export interface AccountApiErrorState {
  code?: string;
  message: string;
  retryAfterSec?: number | null;
}

function formatPasswordError(
  error: AccountPasswordValidationError,
  t: ReturnType<typeof useI18n>['t'],
): string {
  switch (error.kind) {
    case 'empty':
      return t('account.password.validation.passwordEmpty');
    case 'nul':
      return t('account.password.validation.passwordNul');
    case 'too_short':
      return t('account.password.validation.passwordTooShort', {
        chars: error.chars,
        bytes: error.bytes,
      });
    case 'too_long':
      return t('account.password.validation.passwordTooLong', { bytes: error.bytes });
  }
}

export function useChangePassword(onDirtyChange: (dirty: boolean) => void) {
  const { admin, syncCsrf } = useAuth();
  const { toast } = useToast();
  const { t } = useI18n();
  const queryClient = useQueryClient();

  const [currentPassword, setCurrentPassword] = useState('');
  const [newPassword, setNewPassword] = useState('');
  const [confirmPassword, setConfirmPassword] = useState('');
  const [totpCode, setTotpCode] = useState('');

  const [fieldErrors, setFieldErrors] = useState<ChangePasswordFieldErrors>({});
  const [apiError, setApiError] = useState<AccountApiErrorState | null>(null);
  const [retryCountdown, setRetryCountdown] = useState<number | null>(null);

  const isDirty = Boolean(currentPassword || newPassword || confirmPassword || totpCode);

  useEffect(() => {
    onDirtyChange(isDirty);
  }, [isDirty, onDirtyChange]);

  useEffect(() => {
    if (retryCountdown === null || retryCountdown <= 0) return;
    const timer = window.setInterval(() => {
      setRetryCountdown((prev) => (prev !== null && prev > 1 ? prev - 1 : 0));
    }, 1000);
    return () => window.clearInterval(timer);
  }, [retryCountdown]);

  const mutation = useMutation({
    ...accountMutations.changePassword(),
    onSuccess: (res) => {
      if (res.csrf_token) {
        syncCsrf(res.csrf_token);
      }
      void queryClient.invalidateQueries({ queryKey: accountKeys.sessions() });
      void queryClient.invalidateQueries({ queryKey: authKeys.me() });
      setCurrentPassword('');
      setNewPassword('');
      setConfirmPassword('');
      setTotpCode('');
      setFieldErrors({});
      setApiError(null);
      setRetryCountdown(null);
      toast({
        severity: 'success',
        title: t('account.password.toastTitle'),
        description: t('account.password.toastDescription'),
      });
    },
    onError: (err) => {
      if (err instanceof ApiError) {
        setApiError({
          code: err.code,
          message: err.error,
          retryAfterSec: err.retryAfterSec,
        });
        setRetryCountdown(err.retryAfterSec && err.retryAfterSec > 0 ? err.retryAfterSec : null);
        return;
      }
      setRetryCountdown(null);
      setApiError({
        message: err instanceof Error ? err.message : t('account.password.fallbackError'),
      });
    },
  });

  const buildPayload = () => ({
    current_password: currentPassword,
    new_password: newPassword,
    ...(admin?.totp_enabled ? { totp_code: totpCode.trim() } : {}),
  });

  const submitChangePassword = (): keyof ChangePasswordFieldErrors | null => {
    const nextErrors: ChangePasswordFieldErrors = {};

    if (!currentPassword) {
      nextErrors.current = t('account.password.validation.currentRequired');
    }

    const pwError = validateNewPassword(newPassword);
    if (pwError) {
      nextErrors.next = formatPasswordError(pwError, t);
    }

    if (confirmPassword !== newPassword) {
      nextErrors.confirm = t('account.password.validation.passwordsMismatch');
    }

    if (admin?.totp_enabled && totpCode.trim().length === 0) {
      nextErrors.totp = t('account.password.validation.totpRequired');
    }

    setFieldErrors(nextErrors);

    if (nextErrors.current) return 'current';
    if (nextErrors.next) return 'next';
    if (nextErrors.confirm) return 'confirm';
    if (nextErrors.totp) return 'totp';

    setApiError(null);
    setRetryCountdown(null);
    mutation.mutate(buildPayload());
    return null;
  };

  const retrySubmit = () => {
    setRetryCountdown(null);
    mutation.mutate(buildPayload());
  };

  return {
    requiresTotp: Boolean(admin?.totp_enabled),
    currentPassword,
    newPassword,
    newPasswordChars: getCodePointLength(newPassword),
    newPasswordBytes: getUtf8ByteLength(newPassword),
    confirmPassword,
    totpCode,
    fieldErrors,
    apiError,
    effectiveRetryAfterSec: retryCountdown !== null ? retryCountdown : apiError?.retryAfterSec,
    isPending: mutation.isPending,
    handleCurrentPasswordChange: (value: string) => {
      setCurrentPassword(value);
      if (fieldErrors.current) setFieldErrors((prev) => ({ ...prev, current: undefined }));
    },
    handleNewPasswordChange: (value: string) => {
      setNewPassword(value);
      if (fieldErrors.next) setFieldErrors((prev) => ({ ...prev, next: undefined }));
    },
    handleConfirmPasswordChange: (value: string) => {
      setConfirmPassword(value);
      if (fieldErrors.confirm) setFieldErrors((prev) => ({ ...prev, confirm: undefined }));
    },
    handleTotpChange: (value: string) => {
      setTotpCode(value);
      if (fieldErrors.totp) setFieldErrors((prev) => ({ ...prev, totp: undefined }));
    },
    submitChangePassword,
    retrySubmit,
  };
}
