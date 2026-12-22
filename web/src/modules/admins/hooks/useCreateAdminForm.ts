import { useState } from 'react';
import { useForm, useStore } from '@tanstack/react-form';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { ApiError } from '@/api/client';
import { useToast } from '@/common/ui';
import { useI18n } from '@/i18n';
import { useDirtyGuard } from '@/modules/live';
import { adminsMutations } from '../api/admins.mutations';
import { adminsKeys } from '../api/admins.queries';
import {
  CREATE_ADMIN_DEFAULT_VALUES,
  buildCreateAdminPayload,
  createAdminFormSchema,
} from '../model/adminForm.schema';
import type { AdminFormErrorCode } from '../model/adminForm.schema';
import { getCodePointLength, getUtf8ByteLength } from '../model/adminUtils';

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

export function translateAdminFormError(
  code: string,
  passwordValue: string,
  t: ReturnType<typeof useI18n>['t'],
): string {
  switch (code as AdminFormErrorCode) {
    case 'usernameLength':
      return t('admins.validation.usernameLength');
    case 'usernamePattern':
      return t('admins.validation.usernamePattern');
    case 'passwordEmpty':
      return t('admins.validation.passwordEmpty');
    case 'passwordNul':
      return t('admins.validation.passwordNul');
    case 'passwordTooShort':
      return t('admins.validation.passwordTooShort', { chars: getCodePointLength(passwordValue) });
    case 'passwordTooLong':
      return t('admins.validation.passwordTooLong', { bytes: getUtf8ByteLength(passwordValue) });
    case 'passwordsMismatch':
      return t('admins.validation.passwordsMismatch');
    case 'currentPasswordRequired':
      return t('admins.validation.currentPasswordRequired');
    case 'totpRequired':
      return t('admins.validation.totpRequired');
    default:
      return code;
  }
}

export function useCreateAdminForm(
  open: boolean,
  onOpenChange: (open: boolean) => void,
  onInvalidField?: (field: keyof CreateAdminFieldErrors) => void,
) {
  const { toast } = useToast();
  const { t } = useI18n();
  const queryClient = useQueryClient();

  const [apiError, setApiError] = useState<AdminApiErrorState | null>(null);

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
          form.setErrorMap({
            onSubmit: {
              fields: {
                username: err.error || t('admins.createDialog.duplicateUsernameFallback'),
              },
            },
          });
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

  const form = useForm({
    defaultValues: CREATE_ADMIN_DEFAULT_VALUES,
    validators: {
      onSubmit: ({ value }) => {
        const parsed = createAdminFormSchema.safeParse(value);
        if (parsed.success) return undefined;
        const fields: Partial<Record<'username' | 'password' | 'confirmPassword', string>> = {};
        for (const issue of parsed.error.issues) {
          const key = issue.path[0];
          if ((key === 'username' || key === 'password' || key === 'confirmPassword') && !fields[key]) {
            fields[key] = translateAdminFormError(issue.message, value.password, t);
          }
        }
        return { fields };
      },
    },
    onSubmitInvalid: ({ formApi }) => {
      const meta = formApi.state.fieldMeta;
      if (meta.username?.errors?.length) {
        onInvalidField?.('username');
      } else if (meta.password?.errors?.length) {
        onInvalidField?.('password');
      } else if (meta.confirmPassword?.errors?.length) {
        onInvalidField?.('confirm');
      }
    },
    onSubmit: ({ value }) => {
      setApiError(null);
      createMutation.mutate(buildCreateAdminPayload(value));
    },
  });

  const isDirty = useStore(form.store, (state) => !state.isDefaultValue);
  const passwordValue = useStore(form.store, (state) => state.values.password);

  useDirtyGuard({
    isDirty: open && isDirty,
    scope: 'admin',
    message: t('admins.createDialog.dirtyGuard'),
  });

  const resetForm = () => {
    form.reset();
    setApiError(null);
  };

  const handleOpenChange = (nextOpen: boolean) => {
    if (!nextOpen && createMutation.isPending) {
      return;
    }
    if (!nextOpen) {
      resetForm();
    }
    onOpenChange(nextOpen);
  };

  const isServiceBusy = apiError?.code === 'service_busy' || apiError?.code === 'service_unavailable';

  return {
    form,
    isDirty,
    passwordLength: passwordValue.length,
    passwordChars: passwordValue.length > 0 ? getCodePointLength(passwordValue) : 0,
    passwordBytes: passwordValue.length > 0 ? getUtf8ByteLength(passwordValue) : 0,
    apiError,
    isServiceBusy,
    isPending: createMutation.isPending,
    handleOpenChange,
    submitCreate: () => {
      void form.handleSubmit();
    },
  };
}
