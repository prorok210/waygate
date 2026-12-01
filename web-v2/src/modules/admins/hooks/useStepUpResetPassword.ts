import { useState } from 'react';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { ApiError } from '@/api/client';
import type { AdminDTO } from '@/api/types';
import { useToast } from '@/common/ui';
import { useI18n } from '@/i18n';
import { useAuth } from '@/modules/auth';
import { adminsMutations } from '../api/admins.mutations';
import { adminsKeys } from '../api/admins.queries';
import { getUtf8ByteLength, isValidTotpCode, validateAdminPassword } from '../model/adminUtils';
import type { AdminPasswordValidationError } from '../model/adminUtils';
import type { AdminApiErrorState } from './useCreateAdminForm';

export interface StepUpResetFieldErrors {
  newPassword?: string;
  confirmPassword?: string;
  currentPassword?: string;
  totpCode?: string;
}

function formatPasswordError(
  error: AdminPasswordValidationError,
  t: ReturnType<typeof useI18n>['t'],
): string {
  switch (error.kind) {
    case 'empty':
      return t('admins.validation.passwordEmpty');
    case 'nul':
      return t('admins.validation.passwordNul');
    case 'too_short':
      return t('admins.validation.passwordTooShort', { bytes: error.bytes });
    case 'too_long':
      return t('admins.validation.passwordTooLong', { bytes: error.bytes });
  }
}

export function useStepUpResetPassword(target: AdminDTO | null, onOpenChange: (open: boolean) => void) {
  const { admin: currentAdmin, clearSession } = useAuth();
  const { toast } = useToast();
  const { t } = useI18n();
  const queryClient = useQueryClient();

  const [newPassword, setNewPassword] = useState('');
  const [confirmPassword, setConfirmPassword] = useState('');
  const [currentPassword, setCurrentPassword] = useState('');
  const [totpCode, setTotpCode] = useState('');
  const [fieldErrors, setFieldErrors] = useState<StepUpResetFieldErrors>({});
  const [apiError, setApiError] = useState<AdminApiErrorState | null>(null);

  const isOpen = Boolean(target);
  const isSelfTarget = Boolean(target && currentAdmin && target.id === currentAdmin.id);
  const requiresTotp = Boolean(currentAdmin?.totp_enabled);

  const resetForm = () => {
    setNewPassword('');
    setConfirmPassword('');
    setCurrentPassword('');
    setTotpCode('');
    setFieldErrors({});
    setApiError(null);
  };

  const resetMutation = useMutation({
    ...adminsMutations.resetPassword(),
    onSuccess: () => {
      const targetName = target?.username ?? t('admins.resetDialog.newPasswordFallbackTarget');
      const resetSelf = isSelfTarget;
      void queryClient.invalidateQueries({ queryKey: adminsKeys.all() });
      resetForm();
      onOpenChange(false);

      if (resetSelf) {
        toast({
          severity: 'info',
          title: t('admins.toasts.selfResetTitle'),
          description: t('admins.toasts.selfResetDescription'),
        });
        clearSession();
        return;
      }

      toast({
        severity: 'success',
        title: t('admins.toasts.peerResetTitle', { username: targetName }),
        description: t('admins.toasts.peerResetDescription'),
      });
    },
    onError: (err) => {
      if (err instanceof ApiError) {
        setApiError({
          code: err.code,
          message: err.error,
          retryAfterSec: err.retryAfterSec,
        });
        return;
      }
      setApiError({
        message: err instanceof Error ? err.message : t('admins.resetDialog.fallbackError'),
      });
    },
  });

  const handleOpenChange = (nextOpen: boolean) => {
    if (!nextOpen && resetMutation.isPending) {
      return;
    }
    if (!nextOpen) {
      resetForm();
    }
    onOpenChange(nextOpen);
  };

  const submitReset = (): keyof StepUpResetFieldErrors | null => {
    if (!target) {
      setApiError({ message: t('admins.resetDialog.noTargetError') });
      return null;
    }

    const nextErrors: StepUpResetFieldErrors = {};

    const pwErr = validateAdminPassword(newPassword);
    if (pwErr) {
      nextErrors.newPassword = formatPasswordError(pwErr, t);
    }

    if (confirmPassword !== newPassword) {
      nextErrors.confirmPassword = t('admins.validation.passwordsMismatch');
    }

    if (!currentPassword) {
      nextErrors.currentPassword = t('admins.validation.currentPasswordRequired');
    }

    if (requiresTotp && !isValidTotpCode(totpCode)) {
      nextErrors.totpCode = t('admins.validation.totpRequired');
    }

    setFieldErrors(nextErrors);

    if (nextErrors.newPassword) return 'newPassword';
    if (nextErrors.confirmPassword) return 'confirmPassword';
    if (nextErrors.currentPassword) return 'currentPassword';
    if (nextErrors.totpCode) return 'totpCode';

    setApiError(null);
    resetMutation.mutate({
      id: target.id,
      body: {
        new_password: newPassword,
        current_password: currentPassword,
        ...(requiresTotp ? { totp_code: totpCode.trim() } : {}),
      },
    });
    return null;
  };

  const isServiceBusy = apiError?.code === 'service_busy' || apiError?.code === 'service_unavailable';

  return {
    isOpen,
    isSelfTarget,
    requiresTotp,
    newPassword,
    newPasswordBytes: newPassword.length > 0 ? getUtf8ByteLength(newPassword) : 0,
    confirmPassword,
    currentPassword,
    totpCode,
    fieldErrors,
    apiError,
    isServiceBusy,
    isPending: resetMutation.isPending,
    handleNewPasswordChange: (value: string) => {
      setNewPassword(value);
      if (fieldErrors.newPassword) {
        setFieldErrors((prev) => ({ ...prev, newPassword: undefined }));
      }
    },
    handleConfirmPasswordChange: (value: string) => {
      setConfirmPassword(value);
      if (fieldErrors.confirmPassword) {
        setFieldErrors((prev) => ({ ...prev, confirmPassword: undefined }));
      }
    },
    handleCurrentPasswordChange: (value: string) => {
      setCurrentPassword(value);
      if (fieldErrors.currentPassword) {
        setFieldErrors((prev) => ({ ...prev, currentPassword: undefined }));
      }
    },
    handleTotpChange: (value: string) => {
      setTotpCode(value);
      if (fieldErrors.totpCode) {
        setFieldErrors((prev) => ({ ...prev, totpCode: undefined }));
      }
    },
    handleOpenChange,
    submitReset,
  };
}
