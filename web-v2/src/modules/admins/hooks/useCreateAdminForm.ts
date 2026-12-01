import { useState } from 'react';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { ApiError } from '@/api/client';
import { useToast } from '@/common/ui';
import { useI18n } from '@/i18n';
import { useDirtyGuard } from '@/modules/live';
import { adminsMutations } from '../api/admins.mutations';
import { adminsKeys } from '../api/admins.queries';
import { getUtf8ByteLength, validateAdminPassword, validateAdminUsername } from '../model/adminUtils';
import type { AdminPasswordValidationError } from '../model/adminUtils';

export interface CreateAdminFieldErrors {
  username?: string;
  password?: string;
  confirm?: string;
}

export interface AdminApiErrorState {
  code?: string;
  message: string;
  retryAfterSec?: number | null;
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

export function useCreateAdminForm(open: boolean, onOpenChange: (open: boolean) => void) {
  const { toast } = useToast();
  const { t } = useI18n();
  const queryClient = useQueryClient();

  const [username, setUsername] = useState('');
  const [password, setPassword] = useState('');
  const [confirmPassword, setConfirmPassword] = useState('');
  const [fieldErrors, setFieldErrors] = useState<CreateAdminFieldErrors>({});
  const [apiError, setApiError] = useState<AdminApiErrorState | null>(null);

  const isDirty = Boolean(username || password || confirmPassword);

  useDirtyGuard({
    isDirty: open && isDirty,
    message: t('admins.createDialog.dirtyGuard'),
  });

  const resetForm = () => {
    setUsername('');
    setPassword('');
    setConfirmPassword('');
    setFieldErrors({});
    setApiError(null);
  };

  const createMutation = useMutation({
    ...adminsMutations.create(),
    onSuccess: (created) => {
      void queryClient.invalidateQueries({ queryKey: adminsKeys.all() });
      toast({
        severity: 'success',
        title: t('admins.toasts.createdTitle'),
        description: t('admins.toasts.createdDescription', { username: created.username }),
      });
      resetForm();
      onOpenChange(false);
    },
    onError: (err) => {
      if (err instanceof ApiError) {
        if (err.status === 409) {
          setFieldErrors((prev) => ({
            ...prev,
            username: err.error || t('admins.createDialog.duplicateUsernameFallback'),
          }));
        }
        setApiError({
          code: err.code,
          message: err.error,
          retryAfterSec: err.retryAfterSec,
        });
        return;
      }
      setApiError({
        message: err instanceof Error ? err.message : t('admins.createDialog.fallbackError'),
      });
    },
  });

  const handleOpenChange = (nextOpen: boolean) => {
    if (!nextOpen && createMutation.isPending) {
      return;
    }
    if (!nextOpen) {
      resetForm();
    }
    onOpenChange(nextOpen);
  };

  const submitCreate = (): keyof CreateAdminFieldErrors | null => {
    const nextErrors: CreateAdminFieldErrors = {};
    const userErr = validateAdminUsername(username);
    if (userErr === 'length') {
      nextErrors.username = t('admins.validation.usernameLength');
    } else if (userErr === 'pattern') {
      nextErrors.username = t('admins.validation.usernamePattern');
    }

    const pwErr = validateAdminPassword(password);
    if (pwErr) {
      nextErrors.password = formatPasswordError(pwErr, t);
    }

    if (confirmPassword !== password) {
      nextErrors.confirm = t('admins.validation.passwordsMismatch');
    }

    setFieldErrors(nextErrors);

    if (nextErrors.username) return 'username';
    if (nextErrors.password) return 'password';
    if (nextErrors.confirm) return 'confirm';

    setApiError(null);
    createMutation.mutate({
      username: username.trim(),
      password,
    });
    return null;
  };

  const handleUsernameChange = (value: string) => {
    setUsername(value);
    if (fieldErrors.username) {
      setFieldErrors((prev) => ({ ...prev, username: undefined }));
    }
  };

  const handlePasswordChange = (value: string) => {
    setPassword(value);
    if (fieldErrors.password) {
      setFieldErrors((prev) => ({ ...prev, password: undefined }));
    }
  };

  const handleConfirmChange = (value: string) => {
    setConfirmPassword(value);
    if (fieldErrors.confirm) {
      setFieldErrors((prev) => ({ ...prev, confirm: undefined }));
    }
  };

  const isServiceBusy = apiError?.code === 'service_busy' || apiError?.code === 'service_unavailable';

  return {
    username,
    password,
    confirmPassword,
    passwordBytes: password.length > 0 ? getUtf8ByteLength(password) : 0,
    fieldErrors,
    apiError,
    isServiceBusy,
    isPending: createMutation.isPending,
    handleUsernameChange,
    handlePasswordChange,
    handleConfirmChange,
    handleOpenChange,
    submitCreate,
  };
}
