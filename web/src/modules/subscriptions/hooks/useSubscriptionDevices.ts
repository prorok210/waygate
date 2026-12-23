import { useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ApiError } from '@/api/client';
import type { Schemas } from '@/api/types';
import { subscriptionsKeys } from '@/api/queryKeys';
import { useToast } from '@/common/ui';
import { useI18n } from '@/i18n';
import { subscriptionDevicesApi, subscriptionDevicesQueries } from '../api/accessGroups.api';

export function useSubscriptionDevices(subscriptionId: number | null, enabled: boolean) {
  const queryClient = useQueryClient();
  const { toast } = useToast();
  const { t } = useI18n();
  const [revokeTarget, setRevokeTarget] = useState<Schemas['SubscriptionDeviceDTO'] | null>(null);

  const devicesQuery = useQuery({
    ...subscriptionDevicesQueries.list(subscriptionId ?? 0),
    enabled: enabled && subscriptionId !== null && subscriptionId > 0,
  });

  const revokeMutation = useMutation({
    mutationFn: ({ subId, deviceId }: { subId: number; deviceId: number }) =>
      subscriptionDevicesApi.remove(subId, deviceId),
    onSuccess: async (_res, vars) => {
      setRevokeTarget(null);
      await Promise.all([
        queryClient.invalidateQueries({ queryKey: subscriptionsKeys.devices(vars.subId) }),
        queryClient.invalidateQueries({ queryKey: subscriptionsKeys.all() }),
      ]);
      toast({ severity: 'success', title: t('subscriptions.deliveryDrawer.devicesRevokedToast') });
    },
    onError: (err) => {
      const msg = err instanceof ApiError ? err.error : t('subscriptions.deliveryDrawer.devicesRevokeError');
      toast({ severity: 'error', title: msg });
    },
  });

  return {
    devices: devicesQuery.data?.items ?? [],
    maxDevices: devicesQuery.data?.max_devices ?? 0,
    hwidMode: devicesQuery.data?.hwid_mode ?? 'off',
    isLoading: devicesQuery.isLoading,
    errorMessage: devicesQuery.isError
      ? devicesQuery.error instanceof ApiError
        ? devicesQuery.error.error
        : t('subscriptions.deliveryDrawer.devicesLoadError')
      : null,
    retry: () => void devicesQuery.refetch(),
    revokeTarget,
    setRevokeTarget,
    revoking: revokeMutation.isPending,
    confirmRevoke: async () => {
      if (subscriptionId !== null && revokeTarget) {
        await revokeMutation.mutateAsync({ subId: subscriptionId, deviceId: revokeTarget.id });
      }
    },
  };
}
