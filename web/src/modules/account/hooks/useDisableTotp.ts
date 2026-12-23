import { useState } from 'react';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { ApiError } from '@/api/client';
import { useToast } from '@/common/ui';
import { useI18n } from '@/i18n';
import { authKeys, useAuth } from '@/modules/auth';
import { accountMutations } from '../api/account.mutations';
import { accountKeys } from '../api/account.queries';
import type { AccountApiErrorState } from './useChangePassword';

export function useDisableTotp(onOpenChange: (open: boolean) => void) {
  const { admin, csrfToken, setRecoveryCodesRemaining, setSession } = useAuth();
  const { toast } = useToast();
  const { t } = useI18n();
  const queryClient = useQueryClient();

  const [password, setPassword] = useState('');
  const [code, setCode] = useState('');
  const [errorState, setErrorState] = useState<AccountApiErrorState | null>(null);

  const resetForm = () => {
    setPassword('');
    setCode('');
    setErrorState(null);
  };

  const handleOpenChange = (nextOpen: boolean) => {
    if (!nextOpen && disableMutation.isPending) {
      return;
    }
    if (!nextOpen) {
      resetForm();
    }
    onOpenChange(nextOpen);
  };

  const disableMutation = useMutation({
    ...accountMutations.disableTotp(),
    onSuccess: (res) => {
      if (admin) {
        setSession(
          {
            ...admin,
            totp_enabled: res.totp_enabled,
          },
          res.csrf_token ?? csrfToken ?? '',
        );
      }
      setRecoveryCodesRemaining(0);
      void queryClient.invalidateQueries({ queryKey: authKeys.me() });
      void queryClient.invalidateQueries({ queryKey: accountKeys.sessions() });
      toast({
        severity: 'success',
        title: t('account.disableTotp.toastTitle'),
        description: t('account.disableTotp.toastDescription'),
      });
      resetForm();
      onOpenChange(false);
    },
    onError: (err) => {
      if (err instanceof ApiError) {
        setErrorState({
          code: err.code,
          message: err.error,
          retryAfterSec: err.retryAfterSec,
        });
        return;
      }
      setErrorState({
        message: err instanceof Error ? err.message : t('account.disableTotp.fallbackError'),
      });
    },
  });

  const handleConfirm = async () => {
    if (!password) {
      setErrorState({ message: t('account.disableTotp.passwordRequired') });
      return;
    }
    if (!code.trim()) {
      setErrorState({ message: t('account.disableTotp.codeRequired') });
      return;
    }
    setErrorState(null);
    try {
      await disableMutation.mutateAsync({
        password,
        code: code.trim(),
      });
    } catch {
      // Handled by onError to keep dialog open
    }
  };

  return {
    password,
    setPassword,
    code,
    setCode,
    errorState,
    isPending: disableMutation.isPending,
    handleOpenChange,
    handleConfirm,
  };
}
