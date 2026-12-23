import { useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ApiError } from '@/api/client';
import type { Schemas } from '@/api/types';
import { useToast } from '@/common/ui';
import { useI18n } from '@/i18n';
import { useAuth } from '@/modules/auth';
import { apiTokensMutations } from '../api/apiTokens.mutations';
import { apiTokensKeys, apiTokensQueries } from '../api/apiTokens.queries';

export interface RevokeTokenError {
  code?: string;
  message: string;
}

export function useApiTokensTab() {
  const { isOwner } = useAuth();
  const { toast } = useToast();
  const { t } = useI18n();
  const queryClient = useQueryClient();

  const [createOpen, setCreateOpen] = useState(false);
  const [revealedToken, setRevealedToken] = useState<Schemas['CreateAPITokenResponse'] | null>(null);
  const [revokeTarget, setRevokeTarget] = useState<Schemas['APITokenDTO'] | null>(null);
  const [revokeError, setRevokeError] = useState<RevokeTokenError | null>(null);

  const tokensQuery = useQuery({
    ...apiTokensQueries.list(),
    enabled: isOwner,
  });

  const revokeMutation = useMutation({
    ...apiTokensMutations.revoke(),
    onSuccess: (_res, id) => {
      const target =
        revokeTarget?.id === id ? revokeTarget : tokensQuery.data?.items.find((x) => x.id === id);
      void queryClient.invalidateQueries({ queryKey: apiTokensKeys.all() });
      toast({
        severity: 'success',
        title: t('apiTokens.toasts.revokedTitle'),
        description: t('apiTokens.toasts.revokedDescription', {
          name: target?.name ?? `#${id}`,
        }),
      });
      setRevokeError(null);
      setRevokeTarget(null);
    },
    onError: (err) => {
      void queryClient.invalidateQueries({ queryKey: apiTokensKeys.all() });
      if (err instanceof ApiError) {
        setRevokeError({ code: err.code, message: err.error });
        return;
      }
      setRevokeError({
        message: err instanceof Error ? err.message : t('apiTokens.revokeDialog.fallbackError'),
      });
    },
  });

  const errorMessage = tokensQuery.error
    ? tokensQuery.error instanceof ApiError
      ? tokensQuery.error.error
      : t('apiTokens.loadError')
    : null;

  const confirmRevoke = async () => {
    if (!revokeTarget) return;
    try {
      await revokeMutation.mutateAsync(revokeTarget.id);
    } catch {
      // Handled via onError to keep dialog open
    }
  };

  return {
    isOwner,
    tokens: tokensQuery.data?.items ?? [],
    isLoading: tokensQuery.isLoading,
    errorMessage,
    retry: () => void tokensQuery.refetch(),
    createOpen,
    setCreateOpen,
    revealedToken,
    handleCreated: (res: Schemas['CreateAPITokenResponse']) => {
      setCreateOpen(false);
      setRevealedToken(res);
    },
    closeRevealedToken: () => setRevealedToken(null),
    revokeTarget,
    revokeError,
    isRevoking: revokeMutation.isPending,
    openRevokeDialog: (target: Schemas['APITokenDTO']) => {
      setRevokeError(null);
      setRevokeTarget(target);
    },
    closeRevokeDialog: () => {
      setRevokeError(null);
      setRevokeTarget(null);
    },
    confirmRevoke,
  };
}
