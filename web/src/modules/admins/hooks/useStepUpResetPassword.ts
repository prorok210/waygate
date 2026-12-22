import { useState } from 'react';
import { useForm, useStore } from '@tanstack/react-form';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { ApiError } from '@/api/client';
import type { Schemas } from '@/api/types';
import { useToast } from '@/common/ui';
import { useI18n } from '@/i18n';
import { useAuth } from '@/modules/auth';
import { adminsMutations } from '../api/admins.mutations';
import { adminsKeys } from '../api/admins.queries';
import {
  STEP_UP_RESET_DEFAULT_VALUES,
  buildResetPasswordPayload,
  createStepUpResetFormSchema,
} from '../model/adminForm.schema';
import { getCodePointLength, getUtf8ByteLength } from '../model/adminUtils';
import { translateAdminFormError } from './useCreateAdminForm';
import type { AdminApiErrorState } from './useCreateAdminForm';

export interface StepUpResetFieldErrors {
  newPassword?: string;
  confirmPassword?: string;
  currentPassword?: string;
  totpCode?: string;
}

export function useStepUpResetPassword(
  target: Schemas['AdminDTO'] | null,
  onOpenChange: (open: boolean) => void,
  onInvalidField?: (field: keyof StepUpResetFieldErrors) => void,
) {
  const { admin: currentAdmin, clearSession } = useAuth();
  const { toast } = useToast();
  const { t } = useI18n();
  const queryClient = useQueryClient();

  const [apiError, setApiError] = useState<AdminApiErrorState | null>(null);

  const isOpen = Boolean(target);
  const isSelfTarget = Boolean(target && currentAdmin && target.id === currentAdmin.id);
  const requiresTotp = Boolean(currentAdmin?.totp_enabled);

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

  const form = useForm({
    defaultValues: STEP_UP_RESET_DEFAULT_VALUES,
    validators: {
      onSubmit: ({ value }) => {
        if (!target) {
          setApiError({ message: t('admins.resetDialog.noTargetError') });
          return { form: t('admins.resetDialog.noTargetError'), fields: {} };
        }
        const parsed = createStepUpResetFormSchema(requiresTotp).safeParse(value);
        if (parsed.success) return undefined;
        const fields: Partial<Record<keyof StepUpResetFieldErrors, string>> = {};
        for (const issue of parsed.error.issues) {
          const key = issue.path[0];
          if (
            (key === 'newPassword' ||
              key === 'confirmPassword' ||
              key === 'currentPassword' ||
              key === 'totpCode') &&
            !fields[key]
          ) {
            fields[key] = translateAdminFormError(issue.message, value.newPassword, t);
          }
        }
        return { fields };
      },
    },
    onSubmitInvalid: ({ formApi }) => {
      const meta = formApi.state.fieldMeta;
      if (meta.newPassword?.errors?.length) {
        onInvalidField?.('newPassword');
      } else if (meta.confirmPassword?.errors?.length) {
        onInvalidField?.('confirmPassword');
      } else if (meta.currentPassword?.errors?.length) {
        onInvalidField?.('currentPassword');
      } else if (meta.totpCode?.errors?.length) {
        onInvalidField?.('totpCode');
      }
    },
    onSubmit: ({ value }) => {
      if (!target) {
        setApiError({ message: t('admins.resetDialog.noTargetError') });
        return;
      }
      setApiError(null);
      resetMutation.mutate({
        id: target.id,
        body: buildResetPasswordPayload(value, requiresTotp),
      });
    },
  });

  const newPasswordValue = useStore(form.store, (state) => state.values.newPassword);

  const resetForm = () => {
    form.reset();
    setApiError(null);
  };

  const handleOpenChange = (nextOpen: boolean) => {
    if (!nextOpen && resetMutation.isPending) {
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
    isOpen,
    isSelfTarget,
    requiresTotp,
    newPasswordLength: newPasswordValue.length,
    newPasswordChars: newPasswordValue.length > 0 ? getCodePointLength(newPasswordValue) : 0,
    newPasswordBytes: newPasswordValue.length > 0 ? getUtf8ByteLength(newPasswordValue) : 0,
    apiError,
    isServiceBusy,
    isPending: resetMutation.isPending,
    handleOpenChange,
    submitReset: () => {
      void form.handleSubmit();
    },
  };
}
