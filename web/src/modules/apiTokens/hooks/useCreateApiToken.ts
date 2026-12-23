import { useState } from 'react';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { ApiError } from '@/api/client';
import type { Schemas } from '@/api/types';
import { useToast } from '@/common/ui';
import { useI18n } from '@/i18n';
import { apiTokensMutations } from '../api/apiTokens.mutations';
import { apiTokensKeys } from '../api/apiTokens.queries';
import { validateCreateApiTokenForm } from '../model/apiTokenUtils';
import type { ApiTokenExpiryPreset, ApiTokenScope, CreateApiTokenFieldError } from '../model/apiTokenUtils';

export interface CreateApiTokenError {
  code?: string;
  message: string;
  retryAfterSec?: number;
}

export function useCreateApiToken(
  onOpenChange: (open: boolean) => void,
  onCreated: (res: Schemas['CreateAPITokenResponse']) => void,
) {
  const { toast } = useToast();
  const { t } = useI18n();
  const queryClient = useQueryClient();

  const [name, setName] = useState('');
  const [scopes, setScopes] = useState<ApiTokenScope[]>(['read:nodes', 'read:metrics']);
  const [allowedCidrsRaw, setAllowedCidrsRaw] = useState('');
  const [expiryPreset, setExpiryPreset] = useState<ApiTokenExpiryPreset>('90');
  const [fieldErrors, setFieldErrors] = useState<
    Partial<Record<'name' | 'scopes' | 'allowed_cidrs', CreateApiTokenFieldError>>
  >({});
  const [apiError, setApiError] = useState<CreateApiTokenError | null>(null);

  const reset = () => {
    setName('');
    setScopes(['read:nodes', 'read:metrics']);
    setAllowedCidrsRaw('');
    setExpiryPreset('90');
    setFieldErrors({});
    setApiError(null);
  };

  const isDirty = name.trim().length > 0 || allowedCidrsRaw.trim().length > 0;

  const createMutation = useMutation({
    ...apiTokensMutations.create(),
    onSuccess: (res) => {
      void queryClient.invalidateQueries({ queryKey: apiTokensKeys.all() });
      toast({
        severity: 'success',
        title: t('apiTokens.toasts.createdTitle'),
        description: t('apiTokens.toasts.createdDescription', { name: res.api_token.name }),
      });
      reset();
      onCreated(res);
    },
    onError: (err) => {
      if (err instanceof ApiError) {
        setApiError({
          code: err.code,
          message: err.error,
          retryAfterSec: err.retryAfterSec ?? undefined,
        });
        return;
      }
      setApiError({
        message: err instanceof Error ? err.message : t('apiTokens.createDialog.fallbackError'),
      });
    },
  });

  const handleOpenChange = (nextOpen: boolean) => {
    if (!nextOpen && !createMutation.isPending) {
      reset();
    }
    onOpenChange(nextOpen);
  };

  const toggleScope = (scope: ApiTokenScope) => {
    setScopes((prev) => (prev.includes(scope) ? prev.filter((item) => item !== scope) : [...prev, scope]));
    setFieldErrors((prev) => ({ ...prev, scopes: undefined }));
  };

  const submit = () => {
    const result = validateCreateApiTokenForm({
      name,
      scopes,
      allowedCidrsRaw,
      expiryPreset,
    });
    setFieldErrors(result.errors);
    if (!result.payload) return;
    setApiError(null);
    createMutation.mutate(result.payload);
  };

  return {
    name,
    setName: (val: string) => {
      setName(val);
      setFieldErrors((prev) => ({ ...prev, name: undefined }));
    },
    scopes,
    toggleScope,
    allowedCidrsRaw,
    setAllowedCidrsRaw: (val: string) => {
      setAllowedCidrsRaw(val);
      setFieldErrors((prev) => ({ ...prev, allowed_cidrs: undefined }));
    },
    expiryPreset,
    setExpiryPreset,
    fieldErrors,
    apiError,
    isDirty,
    isPending: createMutation.isPending,
    handleOpenChange,
    submit,
  };
}
