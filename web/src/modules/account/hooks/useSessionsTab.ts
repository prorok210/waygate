import { useMemo, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ApiError } from '@/api/client';
import type { Schemas } from '@/api/types';
import { useToast } from '@/common/ui';
import { useI18n } from '@/i18n';
import { useAuth } from '@/modules/auth';
import { accountMutations } from '../api/account.mutations';
import { accountKeys, accountQueries } from '../api/account.queries';

export function useSessionsTab() {
  const { clearSession } = useAuth();
  const { toast } = useToast();
  const { t } = useI18n();
  const queryClient = useQueryClient();

  const [sessionToRevoke, setSessionToRevoke] = useState<Schemas['SessionInfoDTO'] | null>(null);
  const [revokeOthersOpen, setRevokeOthersOpen] = useState(false);

  const sessionsQuery = useQuery(accountQueries.sessions());

  const sessions = useMemo(() => sessionsQuery.data?.items ?? [], [sessionsQuery.data]);
  const otherSessionsCount = useMemo(() => sessions.filter((session) => !session.current).length, [sessions]);

  const revokeSingleMutation = useMutation({
    ...accountMutations.revokeSession(),
    onSuccess: (_res, id) => {
      const target =
        sessionToRevoke && String(sessionToRevoke.id) === id
          ? sessionToRevoke
          : sessions.find((item) => String(item.id) === id);
      if (target?.current) {
        clearSession();
        return;
      }
      void queryClient.invalidateQueries({ queryKey: accountKeys.sessions() });
      toast({
        severity: 'success',
        title: t('account.sessions.revokeSingleDialog.toastTitle'),
        description: t('account.sessions.revokeSingleDialog.toastDescription', { id }),
      });
      setSessionToRevoke(null);
    },
    onError: (err) => {
      const msg =
        err instanceof ApiError ? err.error : t('account.sessions.revokeSingleDialog.fallbackError');
      toast({
        severity: 'error',
        title: t('account.sessions.revokeSingleDialog.errorTitle'),
        description: msg,
      });
    },
  });

  const revokeOthersMutation = useMutation({
    ...accountMutations.revokeOtherSessions(),
    onSuccess: (res) => {
      void queryClient.invalidateQueries({ queryKey: accountKeys.sessions() });
      toast({
        severity: 'success',
        title: t('account.sessions.revokeOthersDialog.toastTitle'),
        description: t('account.sessions.revokeOthersDialog.toastDescription', {
          count: res.revoked,
        }),
      });
      setRevokeOthersOpen(false);
    },
    onError: (err) => {
      const msg =
        err instanceof ApiError ? err.error : t('account.sessions.revokeOthersDialog.fallbackError');
      toast({
        severity: 'error',
        title: t('account.sessions.revokeOthersDialog.errorTitle'),
        description: msg,
      });
    },
  });

  const errorMessage = sessionsQuery.error
    ? sessionsQuery.error instanceof ApiError
      ? sessionsQuery.error.error
      : t('account.sessions.loadError')
    : null;

  const confirmRevokeSingle = async () => {
    if (!sessionToRevoke) return;
    await revokeSingleMutation.mutateAsync(String(sessionToRevoke.id));
  };

  const confirmRevokeOthers = async () => {
    await revokeOthersMutation.mutateAsync();
  };

  return {
    sessions,
    otherSessionsCount,
    isLoading: sessionsQuery.isLoading,
    errorMessage,
    retry: () => void sessionsQuery.refetch(),
    sessionToRevoke,
    setSessionToRevoke,
    revokeOthersOpen,
    setRevokeOthersOpen,
    isRevokingSingle: revokeSingleMutation.isPending,
    isRevokingOthers: revokeOthersMutation.isPending,
    confirmRevokeSingle,
    confirmRevokeOthers,
  };
}
