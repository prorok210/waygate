import { useCallback, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ApiError } from '@/api/client';
import { accountKeys, authKeys } from '@/api/queryKeys';
import type { Schemas } from '@/api/types';
import { useToast } from '@/common/ui';
import { createPasskeyCredential, isPasskeyCancelledError, isWebAuthnSupported } from '@/common/webauthn';
import { useI18n } from '@/i18n';
import { useAuth } from '@/modules/auth';
import { accountMutations } from '../api/account.mutations';
import { accountApi, accountQueries } from '../api/account.queries';

export function usePasskeys() {
  const { passkeysEnabled, setPasskeysCount } = useAuth();
  const { toast } = useToast();
  const { t } = useI18n();
  const queryClient = useQueryClient();

  const browserSupported = isWebAuthnSupported();
  const [label, setLabel] = useState('');
  const [labelError, setLabelError] = useState<string | undefined>(undefined);
  const [actionError, setActionError] = useState<string | undefined>(undefined);
  const [registering, setRegistering] = useState(false);
  const [pendingDelete, setPendingDelete] = useState<Schemas['PasskeyDTO'] | null>(null);

  const passkeysQuery = useQuery(accountQueries.passkeys());
  const deleteMutation = useMutation(accountMutations.deletePasskey());

  const items = passkeysQuery.data?.items ?? [];

  const handleLabelChange = useCallback((value: string) => {
    setLabel(value);
    setLabelError(undefined);
    setActionError(undefined);
  }, []);

  const handleAddPasskey = useCallback(async () => {
    if (registering || !browserSupported || !passkeysEnabled) return;
    const clean = label.trim();
    if (clean.length === 0) {
      setLabelError(t('account.passkeys.labelRequired'));
      return;
    }
    if (Array.from(clean).length > 64) {
      setLabelError(t('account.passkeys.labelTooLong'));
      return;
    }

    setRegistering(true);
    setLabelError(undefined);
    setActionError(undefined);
    try {
      const begin = await accountApi.beginPasskeyRegister();
      const credential = await createPasskeyCredential(begin.options);
      const created = await accountApi.finishPasskeyRegister({
        challenge_token: begin.challenge_token,
        label: clean,
        credential,
      });
      setLabel('');
      try {
        const refreshed = await queryClient.fetchQuery({ ...accountQueries.passkeys(), staleTime: 0 });
        setPasskeysCount(refreshed.items.length);
      } catch {
        void queryClient.invalidateQueries({ queryKey: accountKeys.passkeys() });
      }
      void queryClient.invalidateQueries({ queryKey: authKeys.me() });
      toast({
        severity: 'success',
        title: t('account.passkeys.addedToastTitle'),
        description: t('account.passkeys.addedToastDescription', { label: created.label }),
      });
    } catch (err) {
      if (isPasskeyCancelledError(err)) {
        setActionError(t('account.passkeys.cancelledError'));
      } else if (err instanceof ApiError) {
        setActionError(
          err.code === 'passkey_limit_reached'
            ? t('account.passkeys.limitReachedError')
            : err.code === 'passkeys_disabled'
              ? t('account.passkeys.disabledError')
              : err.code === 'invalid_label'
                ? t('account.passkeys.labelRequired')
                : err.code === 'invalid_challenge'
                  ? t('auth.passkeyInvalidChallenge')
                  : t('account.passkeys.registerFallbackError'),
        );
      } else {
        setActionError(t('account.passkeys.registerFallbackError'));
      }
    } finally {
      setRegistering(false);
    }
  }, [browserSupported, label, passkeysEnabled, queryClient, registering, setPasskeysCount, t, toast]);

  const handleConfirmDelete = useCallback(async () => {
    if (!pendingDelete) return;
    const target = pendingDelete;
    setActionError(undefined);
    try {
      await deleteMutation.mutateAsync(target.id);
      setPendingDelete(null);
      try {
        const refreshed = await queryClient.fetchQuery({ ...accountQueries.passkeys(), staleTime: 0 });
        setPasskeysCount(refreshed.items.length);
      } catch {
        void queryClient.invalidateQueries({ queryKey: accountKeys.passkeys() });
      }
      void queryClient.invalidateQueries({ queryKey: authKeys.me() });
      toast({
        severity: 'info',
        title: t('account.passkeys.removedToastTitle'),
        description: t('account.passkeys.removedToastDescription', { label: target.label }),
      });
    } catch (err) {
      setPendingDelete(null);
      setActionError(
        err instanceof ApiError && err.code === 'passkeys_disabled'
          ? t('account.passkeys.disabledError')
          : t('account.passkeys.removeFallbackError'),
      );
    }
  }, [deleteMutation, pendingDelete, queryClient, setPasskeysCount, t, toast]);

  return {
    items,
    isLoading: passkeysQuery.isLoading,
    isError: passkeysQuery.isError,
    refetch: () => void passkeysQuery.refetch(),
    browserSupported,
    passkeysEnabled,
    label,
    labelError,
    actionError,
    registering,
    pendingDelete,
    isDeleting: deleteMutation.isPending,
    handleLabelChange,
    handleAddPasskey,
    requestDelete: setPendingDelete,
    cancelDelete: () => setPendingDelete(null),
    handleConfirmDelete,
  };
}
